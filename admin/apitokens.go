package admin

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/lesismal/fit/internal/apitoken"
	"github.com/lesismal/fit/internal/linktoken"
)

// The Admin API's own tokens (decision 040): named bearer tokens kept, by
// their hashes, in the store's section SectionAPITokens, and managed through
// these endpoints of the Admin API and the workbench's Account pages:
//
//	GET    /api-tokens        the tokens, with whether a store keeps them and
//	                          whether an admin.token_file token is accepted too
//	POST   /api-tokens        issue one: {name, note, expires_at | ttl},
//	                          answered with the token, shown this once
//	PATCH  /api-tokens/{id}   change its expiry: {expires_at | ttl}
//	DELETE /api-tokens/{id}   revoke it: its next requests are refused
//
// They are accepted beside the token admin.token_file holds, by the Admin
// API and so by the cluster management API it serves under /cluster/. While
// the API has one (a token_file, or a token here), every request must carry
// one; with neither, only loopback clients reach it, as before. A token acts
// as AdminAPIUser: it can change the manager's own config, so it is a
// cluster-wide administrator's credential.

// SectionAPITokens is the store's section the API tokens are kept in.
const SectionAPITokens = "api_tokens"

// apiTokensVersion is the format the section is written in.
const apiTokensVersion = 1

// Errors of a change of the tokens.
var (
	// errAPITokenNotFound is a token the id names none of.
	errAPITokenNotFound = errors.New("no such API token")
	// errBadAPIToken is a request the tokens cannot answer: the pages and
	// the Admin API answer it 400.
	errBadAPIToken = errors.New("bad API token request")
)

// badAPIToken is an error of what was asked, which Is errBadAPIToken.
type badAPIToken struct{ msg string }

func (e *badAPIToken) Error() string        { return e.msg }
func (e *badAPIToken) Is(target error) bool { return target == errBadAPIToken }

func badAPITokenf(format string, args ...any) error {
	return &badAPIToken{fmt.Sprintf(format, args...)}
}

// apiTokenRecord is a token as the store keeps it: its name and note, its ID,
// and the hash of the token itself, never the token.
type apiTokenRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Note      string `json:"note,omitempty"`
	Hash      string `json:"hash"`
	CreatedAt int64  `json:"created_at,omitempty"`
	ExpiresAt int64  `json:"expires_at,omitempty"`
}

// apiTokenSection is the section's JSON.
type apiTokenSection struct {
	Version int              `json:"version,omitempty"`
	Tokens  []apiTokenRecord `json:"tokens"`
}

// apiToken is a token in memory: its record, and where it was last used,
// kept in atomics so that checking a request takes no lock.
type apiToken struct {
	apiTokenRecord
	lastUsed atomic.Int64
	lastAddr atomic.Pointer[string]
}

// touch records that the token was used at now, from addr.
func (t *apiToken) touch(now int64, addr string) {
	if t.lastUsed.Load() == now {
		return // a second already recorded: no write, and no address kept twice
	}
	t.lastUsed.Store(now)
	if addr != "" {
		t.lastAddr.Store(&addr)
	}
}

// apiTokenView is a token as the pages and the Admin API list it.
type apiTokenView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Note      string `json:"note,omitempty"`
	CreatedAt int64  `json:"created_at,omitempty"`
	ExpiresAt int64  `json:"expires_at,omitempty"`
	Expired   bool   `json:"expired"`
	LastUsed  int64  `json:"last_used,omitempty"`
	LastAddr  string `json:"last_addr,omitempty"`
}

// view is the token as the API lists it at now.
func (t *apiToken) view(now int64) apiTokenView {
	v := apiTokenView{ID: t.ID, Name: t.Name, Note: t.Note, CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt,
		Expired: t.ExpiresAt > 0 && now >= t.ExpiresAt, LastUsed: t.lastUsed.Load()}
	if a := t.lastAddr.Load(); a != nil {
		v.LastAddr = *a
	}
	return v
}

// loadAPITokens reads the API tokens kept in the store beside the config, if
// there is one; Start calls it once, before it serves anything.
func (cs *Configs) loadAPITokens() error {
	st := cs.Sealer()
	if st == nil {
		return cs.tokens.load(nil, nil)
	}
	return cs.tokens.load(st.Section(SectionAPITokens), func(data []byte) error { return st.SetSection(SectionAPITokens, data) })
}

// tokenSet returns the tokens the Admin API accepts beside its token file's.
func (cs *Configs) tokenSet() *apiTokens { return &cs.tokens }

// tokenSnapshot is the tokens as a request checks them: the map is replaced,
// never changed, so that a request reads it without a lock.
type tokenSnapshot struct {
	byHash map[[sha256.Size]byte]*apiToken
	list   []*apiToken
}

// emptyTokens is the snapshot of no tokens.
var emptyTokens = tokenSnapshot{byHash: map[[sha256.Size]byte]*apiToken{}}

// apiTokens are the Admin API's tokens: the snapshot requests check, the
// store's writer, and the order of the changes. Nothing on the request path
// takes the mutex.
type apiTokens struct {
	mu     sync.Mutex // held by load and every change
	snap   atomic.Pointer[tokenSnapshot]
	save   func([]byte) error // writes the store's section; nil without a store
	loaded bool
}

// load reads the section's tokens, a store's JSON or nil, and keeps save,
// which writes a change back; it does nothing a second time. An error is a
// section fit cannot read: the store was written by another fit, or is not
// the section fit wrote.
func (ts *apiTokens) load(section []byte, save func([]byte) error) error {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.loaded {
		return nil
	}
	records, err := parseAPITokenSection(section)
	if err != nil {
		return err
	}
	ts.save = save
	ts.set(records)
	ts.loaded = true
	return nil
}

// parseAPITokenSection reads the section's JSON, nil when there is none, and
// checks every record in it.
func parseAPITokenSection(data []byte) ([]apiTokenRecord, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var sec apiTokenSection
	if err := json.Unmarshal(data, &sec); err != nil {
		return nil, fmt.Errorf("the section is not a JSON object: %w", err)
	}
	if sec.Version > apiTokensVersion {
		return nil, fmt.Errorf("the section is version %d, written by a newer fit; this fit reads version %d", sec.Version, apiTokensVersion)
	}
	if len(sec.Tokens) > apitoken.MaxTokens {
		return nil, fmt.Errorf("%d tokens, more than %d", len(sec.Tokens), apitoken.MaxTokens)
	}
	seen := make(map[string]bool, len(sec.Tokens))
	for i := range sec.Tokens {
		if err := sec.Tokens[i].check(); err != nil {
			return nil, fmt.Errorf("tokens[%d]: %w", i, err)
		}
		if seen[sec.Tokens[i].ID] {
			return nil, fmt.Errorf("tokens[%d]: the ID %q is used twice", i, sec.Tokens[i].ID)
		}
		seen[sec.Tokens[i].ID] = true
	}
	return sec.Tokens, nil
}

// check checks r as the store keeps it.
func (r *apiTokenRecord) check() error {
	switch {
	case !apitoken.ValidID(r.ID):
		return errors.New("the ID is 16 lowercase hex digits")
	case !validAPITokenName(r.Name):
		return fmt.Errorf("the name is 1 to %d characters, without control characters", apitoken.MaxName)
	case len(r.Note) > apitoken.MaxNote:
		return fmt.Errorf("the note is up to %d bytes", apitoken.MaxNote)
	case r.CreatedAt < 0 || r.ExpiresAt < 0:
		return errors.New("the times are seconds since 1970, not negative")
	}
	h, err := hex.DecodeString(r.Hash)
	if err != nil || len(h) != sha256.Size {
		return errors.New("the hash is 64 hex digits")
	}
	return nil
}

// validAPITokenName reports whether name is a token's name: 1 to
// apitoken.MaxName characters, without control characters.
func validAPITokenName(name string) bool {
	n := len([]rune(name))
	return n > 0 && n <= apitoken.MaxName && strings.IndexFunc(name, unicode.IsControl) < 0
}

// set makes records the tokens, and their snapshot, requests check.
func (ts *apiTokens) set(records []apiTokenRecord) {
	snap := &tokenSnapshot{byHash: make(map[[sha256.Size]byte]*apiToken, len(records)), list: make([]*apiToken, 0, len(records))}
	for _, rec := range records {
		h, _ := hex.DecodeString(rec.Hash) // checked when the record was made or read
		var key [sha256.Size]byte
		copy(key[:], h)
		tok := &apiToken{apiTokenRecord: rec}
		snap.byHash[key] = tok
		snap.list = append(snap.list, tok)
	}
	ts.snap.Store(snap)
}

// tokens is the tokens as requests check them.
func (ts *apiTokens) tokens() *tokenSnapshot {
	if snap := ts.snap.Load(); snap != nil {
		return snap
	}
	return &emptyTokens
}

// len is how many tokens there are: while there are any, or an
// admin.token_file token is set, the Admin API asks every request for one.
func (ts *apiTokens) len() int { return len(ts.tokens().list) }

// kept reports whether a store keeps the tokens, and so whether a change
// made here lasts past a restart.
func (ts *apiTokens) kept() bool {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return ts.save != nil
}

// verify reports whether token, as a request sent it, is one of the tokens
// and has not expired, and records the use by addr.
func (ts *apiTokens) verify(token, addr string) bool {
	tok, ok := ts.tokens().byHash[apitoken.HashOf(token)]
	if !ok {
		return false
	}
	now := time.Now()
	if tok.ExpiresAt > 0 && now.Unix() >= tok.ExpiresAt {
		return false
	}
	tok.touch(now.Unix(), addr)
	return true
}

// list is the tokens in the order they were kept, the oldest first.
func (ts *apiTokens) list() []apiTokenView {
	snap := ts.tokens()
	now := time.Now().Unix()
	out := make([]apiTokenView, 0, len(snap.list))
	for _, tok := range snap.list {
		out = append(out, tok.view(now))
	}
	return out
}

// get is the token id, or false.
func (ts *apiTokens) get(id string) (apiTokenView, bool) {
	for _, tok := range ts.tokens().list {
		if tok.ID == id {
			return tok.view(time.Now().Unix()), true
		}
	}
	return apiTokenView{}, false
}

// apiTokenIssueReq asks for a token: its name and note, and an expiry by
// expires_at, seconds since 1970, or by ttl, a lifetime from now; neither,
// never.
type apiTokenIssueReq struct {
	Name      string `json:"name"`
	Note      string `json:"note,omitempty"`
	ExpiresAt int64  `json:"expires_at,omitempty"`
	TTL       string `json:"ttl,omitempty"`
}

// apiTokenExpiryReq changes a token's expiry, as apiTokenIssueReq's.
type apiTokenExpiryReq struct {
	ExpiresAt int64  `json:"expires_at,omitempty"`
	TTL       string `json:"ttl,omitempty"`
}

// apiTokenIssued is a token made: Token is shown this once and kept nowhere.
type apiTokenIssued struct {
	Token string `json:"token"`
	apiTokenView
}

// expiry is the expiry at or ttl asks for, from now.
func apiTokenExpiry(at int64, ttl string, now time.Time) (int64, error) {
	switch {
	case at != 0 && ttl != "":
		return 0, badAPITokenf("give expires_at or ttl, not both")
	case at < 0:
		return 0, badAPITokenf("expires_at is seconds since 1970, not negative")
	case at != 0 && at <= now.Unix():
		return 0, badAPITokenf("expires_at is in the past")
	case ttl != "":
		d, err := linktoken.ParseTTL(ttl)
		if err != nil {
			return 0, badAPITokenf("%v", err)
		}
		return now.Add(d).Unix(), nil
	}
	return at, nil
}

// records is the tokens as the store keeps them; ts.mu must be held.
func (ts *apiTokens) records() []apiTokenRecord {
	snap := ts.tokens()
	out := make([]apiTokenRecord, len(snap.list))
	for i, tok := range snap.list {
		out[i] = tok.apiTokenRecord
	}
	return out
}

// change applies edit to the records, writes them to the store if there is
// one, and only then makes them the tokens; a store that refuses changes
// nothing.
func (ts *apiTokens) change(edit func([]apiTokenRecord) ([]apiTokenRecord, error)) error {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	next, err := edit(slices.Clone(ts.records()))
	if err != nil {
		return err
	}
	if ts.save != nil {
		data, err := json.Marshal(apiTokenSection{Version: apiTokensVersion, Tokens: next})
		if err != nil {
			return err
		}
		if err := ts.save(data); err != nil {
			return fmt.Errorf("the store: %w", err)
		}
	}
	ts.set(next)
	return nil
}

// issue makes a token, keeps it, and answers it, its secret shown this once.
func (ts *apiTokens) issue(req apiTokenIssueReq) (apiTokenIssued, error) {
	name, note := strings.TrimSpace(req.Name), strings.TrimSpace(req.Note)
	now := time.Now()
	exp, err := apiTokenExpiry(req.ExpiresAt, req.TTL, now)
	if err != nil {
		return apiTokenIssued{}, err
	}
	if !validAPITokenName(name) {
		return apiTokenIssued{}, badAPITokenf("a token's name is 1 to %d characters, without control characters", apitoken.MaxName)
	}
	if len(note) > apitoken.MaxNote {
		return apiTokenIssued{}, badAPITokenf("a token's note is up to %d bytes", apitoken.MaxNote)
	}
	made := apitoken.New()
	rec := apiTokenRecord{ID: made.ID, Name: name, Note: note, Hash: made.Hash(), CreatedAt: now.Unix(), ExpiresAt: exp}
	err = ts.change(func(records []apiTokenRecord) ([]apiTokenRecord, error) {
		if len(records) >= apitoken.MaxTokens {
			return nil, badAPITokenf("the API has %d tokens, as many as it may: revoke one first", len(records))
		}
		return append(records, rec), nil
	})
	if err != nil {
		return apiTokenIssued{}, err
	}
	v, _ := ts.get(made.ID)
	return apiTokenIssued{Token: made.String(), apiTokenView: v}, nil
}

// setExpiry changes token id's expiry; one in the past refuses its requests
// from now on.
func (ts *apiTokens) setExpiry(id string, req apiTokenExpiryReq) (apiTokenView, error) {
	exp, err := apiTokenExpiry(req.ExpiresAt, req.TTL, time.Now())
	if err != nil {
		return apiTokenView{}, err
	}
	err = ts.change(func(records []apiTokenRecord) ([]apiTokenRecord, error) {
		i := slices.IndexFunc(records, func(r apiTokenRecord) bool { return r.ID == id })
		if i < 0 {
			return nil, errAPITokenNotFound
		}
		records[i].ExpiresAt = exp
		return records, nil
	})
	if err != nil {
		return apiTokenView{}, err
	}
	v, _ := ts.get(id)
	return v, nil
}

// revoke removes token id: its requests are refused from the next one on.
func (ts *apiTokens) revoke(id string) error {
	return ts.change(func(records []apiTokenRecord) ([]apiTokenRecord, error) {
		i := slices.IndexFunc(records, func(r apiTokenRecord) bool { return r.ID == id })
		if i < 0 {
			return nil, errAPITokenNotFound
		}
		return slices.Delete(records, i, i+1), nil
	})
}

// apiTokensBody is GET /api-tokens's answer: the tokens, whether a store
// keeps them, whether admin.token_file's token is accepted beside them, and
// whether the API asks every request for a token.
type apiTokensBody struct {
	Tokens    []apiTokenView `json:"tokens"`
	Store     bool           `json:"store"`
	TokenFile bool           `json:"token_file"`
	Enforced  bool           `json:"enforced"`
}

// apiTokenError answers err, a change of the tokens'.
func apiTokenError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errAPITokenNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errBadAPIToken):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func (s *Server) listAPITokens(w http.ResponseWriter, _ *http.Request) {
	ts := s.configs.tokenSet()
	writeJSON(w, http.StatusOK, apiTokensBody{Tokens: ts.list(), Store: ts.kept(), TokenFile: s.tokenFile, Enforced: s.token != nil || s.tokenFile || ts.len() > 0})
}

func (s *Server) issueAPIToken(w http.ResponseWriter, r *http.Request) {
	var req apiTokenIssueReq
	if !s.readTokenBody(w, r, &req) {
		return
	}
	is, err := s.configs.tokenSet().issue(req)
	if err != nil {
		apiTokenError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, is)
}

func (s *Server) apiTokenExpiry(w http.ResponseWriter, r *http.Request) {
	var req apiTokenExpiryReq
	if !s.readTokenBody(w, r, &req) {
		return
	}
	v, err := s.configs.tokenSet().setExpiry(r.PathValue("id"), req)
	if err != nil {
		apiTokenError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) revokeAPIToken(w http.ResponseWriter, r *http.Request) {
	if err := s.configs.tokenSet().revoke(r.PathValue("id")); err != nil {
		apiTokenError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
