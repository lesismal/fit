package admin

import (
	"encoding/json"
	"net/http"

	"golang.org/x/crypto/bcrypt"
)

// hashSlots bounds the bcrypt hashes POST /hash-password makes at once:
// each takes the CPU for a while, as a check of it does.
var hashSlots = make(chan struct{}, 2)

// hashPassword answers POST /hash-password: {"password"} answered with
// {"hash"}, its bcrypt hash at the default cost, as fit hash-password makes
// it, for a page that writes basic_auth's users. The password is neither
// kept nor logged. Past two hashes being made, 503 with Retry-After.
func (s *Server) hashPassword(w http.ResponseWriter, r *http.Request) {
	data, ok := s.readBody(w, r, "application/json")
	if !ok {
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		writeError(w, http.StatusBadRequest, "the body: "+err.Error())
		return
	}
	switch {
	case body.Password == "":
		writeError(w, http.StatusBadRequest, "no password")
		return
	case len(body.Password) > 72:
		writeError(w, http.StatusBadRequest, "bcrypt takes passwords of at most 72 bytes")
		return
	}
	select {
	case hashSlots <- struct{}{}:
	default:
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusServiceUnavailable, "other passwords are being hashed; try again")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	<-hashSlots
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"hash": string(hash)})
}
