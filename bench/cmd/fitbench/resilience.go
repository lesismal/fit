package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// The ports and routes of the benchmark servers the resilience attacks use.
// All servers serve /proxy (through the backend), /proxy/upload,
// /proxy/vendor.js, /proxy/large and /ws; /parse is not served by any of
// them, so the parser-differential attacks report no-endpoint.
const (
	resilienceHTTPPort     = 8080
	resilienceH2CPort      = 8081
	resilienceTLSPort      = 8443
	resilienceLivenessPath = "/proxy"
	resilienceBodyPath     = "/proxy/upload"
	// HttpArena's slow-read, range-bomb, window-stall and abort-storm use a
	// 300 KiB static asset (/static/vendor.js there); /proxy/large stays
	// the 1 MiB response of the throughput download scenario.
	resilienceLargePath   = "/proxy/vendor.js"
	resilienceFixedPath   = "/fixed"
	resilienceParsePath   = "/parse"
	resilienceWSBackend   = "127.0.0.1:9001"
	resilienceBackendAddr = "127.0.0.1:9000"
	resilienceCacheAddr   = "127.0.0.1:9003"
)

// ResilienceKnobs are the attack sizes and box settings, read from the
// environment with HttpArena's RES_* names so its tuning carries over.
type ResilienceKnobs struct {
	Duration    float64 `json:"duration_s"`
	MinDuration float64 `json:"min_duration_s"`
	Settle      float64 `json:"settle_s"`
	Recovery    float64 `json:"recovery_s"`
	Memory      string  `json:"memory"`
	Nofile      int     `json:"nofile"`
	Conns       int     `json:"conns"`
	H2Conns     int     `json:"h2_conns"`
	DecompConns int     `json:"decomp_conns"`
	WSConns     int     `json:"ws_conns"`
	TLSConns    int     `json:"tls_conns"`
	AbortConns  int     `json:"abort_conns"`
	FDConns     int     `json:"fd_conns"`
	FDHold      float64 `json:"fd_hold_s"`
	BodySize    int64   `json:"body_size"`
	Drip        float64 `json:"drip_s"`
	DripBytes   int     `json:"drip_bytes"`
	BombSize    int     `json:"bomb_size"`
	HashdosKeys int     `json:"hashdos_keys"`
	JSONDepth   int     `json:"json_depth"`
	Multipart   int     `json:"multipart_parts"`
	RedosPad    int     `json:"redos_pad"`
	StallStream int     `json:"stall_streams"`
	CLDeclare   int64   `json:"cl_declare"`
	ChunkExt    int     `json:"chunk_ext_size"`
	ChunkCount  int     `json:"chunk_count"`
	HeaderValue int     `json:"header_value_size"`
	HeaderCount int     `json:"header_count"`
	DupHeaders  int     `json:"dup_headers"`
	Pipeline    int     `json:"pipeline_depth"`
	UploadSize  int64   `json:"upload_size"`
	QValue      int     `json:"qvalue_count"`
	CookiePairs int     `json:"cookie_pairs"`
	Percent     int     `json:"percent_count"`
	Range       int     `json:"range_count"`
	Bignum      int     `json:"bignum_digits"`
	WSFrameLen  uint64  `json:"ws_frame_len"`
	WSFragSize  int     `json:"ws_frag_size"`
}

// ResilienceParams are the settings a resilience run records.
type ResilienceParams struct {
	ServerCPUs  string          `json:"server_cpus"`
	BackendCPUs string          `json:"backend_cpus"`
	AttackCPUs  string          `json:"attack_cpus"`
	Attacks     []string        `json:"attacks"`
	Knobs       ResilienceKnobs `json:"knobs"`
}

// ResilienceReport is what a resilience run writes.
type ResilienceReport struct {
	Started  time.Time          `json:"started"`
	Finished time.Time          `json:"finished"`
	Host     map[string]string  `json:"host,omitempty"`
	Params   ResilienceParams   `json:"params"`
	Results  []ResilienceResult `json:"results"`
}

// ResilienceResult is one attack against one server.
type ResilienceResult struct {
	Server          string            `json:"server"`
	Attack          string            `json:"attack"`
	Verdict         string            `json:"verdict"`
	Passed          *bool             `json:"passed"`
	Resource        string            `json:"resource,omitempty"`
	Description     string            `json:"description,omitempty"`
	Skipped         string            `json:"skipped,omitempty"`
	Error           string            `json:"error,omitempty"`
	PeakMemBytes    int64             `json:"peak_mem_bytes,omitempty"`
	BaselineMem     int64             `json:"baseline_mem_bytes,omitempty"`
	MemLimitBytes   int64             `json:"mem_limit_bytes,omitempty"`
	LivenessOK      int               `json:"liveness_ok"`
	LivenessTotal   int               `json:"liveness_total"`
	RecoverySeconds *float64          `json:"recovery_s,omitempty"`
	Recovered       bool              `json:"recovered"`
	OOMKilled       bool              `json:"oom_killed"`
	ExitCode        *int              `json:"exit_code,omitempty"`
	Running         bool              `json:"running"`
	DurationSeconds float64           `json:"duration_s"`
	ServerCPUCores  float64           `json:"server_cpu_cores"`
	ClientCPUCores  float64           `json:"client_cpu_cores"`
	Client          *resilienceClient `json:"client,omitempty"`
	ClientError     string            `json:"client_error,omitempty"`
	Nofile          int               `json:"nofile,omitempty"`
}

type resilienceClient struct {
	Attack          string  `json:"attack"`
	ConnsRequested  int     `json:"conns_requested"`
	Established     int64   `json:"established"`
	Reaped          int64   `json:"reaped"`
	OpenAtEnd       int64   `json:"open_at_end"`
	ConnectErrors   int64   `json:"connect_errors"`
	FramesSent      int64   `json:"frames_sent,omitempty"`
	BytesSent       int64   `json:"bytes_sent,omitempty"`
	DripSentBytes   int64   `json:"drip_sent_bytes,omitempty"`
	EndpointMissing int32   `json:"endpoint_missing,omitempty"`
	Unanswered      int64   `json:"unanswered,omitempty"`
	ElapsedS        float64 `json:"elapsed_s"`
	Client          string  `json:"client"`
}

type resilienceAttackDef struct {
	name, resource, description string
}

// resilienceAttacks are HttpArena's 43 attacks except dheat, which needs a
// TLS client that can offer finite-field DHE (Go's crypto/tls cannot).
var resilienceAttacks = []resilienceAttackDef{
	{"slow-body", "memory", "Drip a large declared body one byte at a time; tests the body-read timeout / whole-body buffering."},
	{"slow-headers", "connections", "Hold connections with an unfinished, ever-growing header block; tests header-read timeout / caps."},
	{"slow-read", "memory", "Request a large response then read it ~1 byte/sec; tests the send/write timeout and response buffering."},
	{"huge-chunk", "memory", "Announce a 0x7fffffffffffffff-byte chunk; tests whether the server pre-allocates the declared chunk buffer."},
	{"tiny-chunk-flood", "cpu", "A chunked body of millions of 1-byte chunks; tests per-chunk framing/dechunk overhead."},
	{"chunk-extension-flood", "cpu", "1-byte chunks each carrying a huge chunk-extension; tests read-amplification in the chunk parser (CVE-2023-39326)."},
	{"chunk-size-overflow", "cpu", "A chunk-size near 2**64; tests whether chunk-size arithmetic overflows and crashes the parser."},
	{"content-length-prealloc", "memory", "Declare a huge Content-Length and send no body; tests whether the read buffer is sized from the declared length (CVE-2026-5440)."},
	{"large-upload", "memory", "A huge uncompressed body delivered fast; tests whole-body buffering and the max-body-size cap."},
	{"expect-100-continue", "memory", "Expect: 100-continue + a large Content-Length, body withheld; tests buffer reservation on the 100-continue handshake (CVE-2020-10705)."},
	{"keepalive-hoard", "connections", "Many complete keep-alive requests held idle; tests the idle-timeout and max-connection caps."},
	{"header-bomb", "memory", "One complete request with a single enormous header value; tests the per-field / total header size cap."},
	{"header-count-flood", "memory", "Very many tiny distinct header fields; tests the header-COUNT cap (CVE-2026-28980 era)."},
	{"duplicate-header-merge", "cpu", "The same header name repeated N times; tests whether duplicates are joined with O(n^2) concatenation before dispatch."},
	{"pipelining-flood", "memory", "Thousands of pipelined requests on one socket, responses unread; tests whether the inbound queue is bounded (CVE-2026-54273)."},
	{"trailer-flood", "memory", "A chunked body followed by an unbounded trailer section; tests the trailer-count cap, a header-limit blind spot (CVE-2026-22815 era)."},
	{"decompression-bomb", "memory", "A small gzip request body that inflates to gigabytes; tests whether request Content-Encoding is decoded unbounded."},
	{"decomp-codec-bypass", "memory", "A deflate bomb labelled Content-Encoding: deflate; tests whether non-gzip request codecs are decoded unbounded (CVE-2026-42587 era)."},
	{"hashdos", "cpu", "A form body of many keys; tests whether the body is parsed into an un-seeded hash map (O(n^2), CVE-2011-3414 era)."},
	{"json-nesting-bomb", "cpu", "A tiny, deeply nested JSON body; tests the recursion-depth cap of the request-body parser (stack overflow -> crash)."},
	{"multipart-flood", "memory", "multipart/form-data with tens of thousands of tiny parts; tests the part/field-count cap."},
	{"redos-headers", "cpu", "Header values crafted for catastrophic regex backtracking; tests the header parsers (Accept/Content-Disposition/Range)."},
	{"qvalue-cpu-bomb", "cpu", "A huge Accept-Language list; tests O(n^2) q-value sorting before dispatch (CVE-2020-27223)."},
	{"cookie-flood", "memory", "One Cookie header of many tiny pairs under the byte cap; tests the cookie-COUNT cap (CVE-2025-58186)."},
	{"percent-decode-quadratic", "cpu", "A path of many percent-encoded tokens; tests super-linear percent-decoding in the router (CVE-2026-45822)."},
	{"range-bomb", "memory", "Many overlapping byte ranges on a large response; tests multipart/byteranges response amplification (Apache-Killer, CVE-2011-3192)."},
	{"json-bignum", "cpu", "A single gigantic JSON numeric literal; tests arbitrary-precision number parsing (BigDecimal / quadratic int, CVE-2023-4043)."},
	{"abort-storm", "descriptors", "Connections dropped at every stage of an exchange (before a byte, mid-request, mid-body, mid-response, mid-TLS-handshake, mid-h2-stream), mostly with a reset, at a cut descriptor limit; tests EPIPE/SIGPIPE handling and that every dropped connection gives its descriptor back."},
	{"fd-exhaustion", "descriptors", "Twice the server's descriptor limit in idle keep-alive connections, held, then released; tests that running out of descriptors neither crashes the server nor spins it, and that it serves again afterwards."},
	{"continuation-flood", "memory", "Endless HTTP/2 CONTINUATION frames with no END_HEADERS (CVE-2024-27316); tests the header-block cap."},
	{"hpack-bomb", "memory", "One ~4 KB HPACK dynamic-table entry referenced by thousands of 1-byte indices (CVE-2016-6581 family); tests header-list size caps."},
	{"rapid-reset", "cpu", "Open-then-immediately-RST streams in a tight loop (CVE-2023-44487); tests unbounded stream dispatch."},
	{"madeyoureset", "cpu", "Force server-side RST via WINDOW_UPDATE(0) per stream (CVE-2025-8671); tests the Rapid-Reset-mitigation bypass."},
	{"settings-flood", "cpu", "Flood SETTINGS frames the peer must ACK (CVE-2019-9515)."},
	{"ping-flood", "cpu", "Flood PING frames the peer must ACK (CVE-2019-9512)."},
	{"empty-frame-flood", "cpu", "Flood zero-length DATA frames with no END_STREAM (CVE-2019-9518); tests per-frame overhead handling."},
	{"window-stall", "memory", "Open many streams at a 0 flow-control window and never grant it (CVE-2019-9517); tests stalled-stream buffering/timeouts."},
	{"ws-giant-frame", "memory", "A WebSocket frame header declaring a 2**63 payload length; tests receive-buffer pre-allocation from the declared length."},
	{"ws-fragment-bomb", "memory", "Endless WebSocket continuation frames with no FIN; tests the fragment-aggregation cap (CVE-2026-48779)."},
	{"ws-deflate-bomb", "memory", "A permessage-deflate frame that inflates to gigabytes; tests the inflated-message cap (CVE-2026-1526 era)."},
	{"ws-pong-flood", "memory", "Flood PING frames, never read; tests whether the auto-PONG queue is bounded (CVE-2026-109932)."},
	{"tls-handshake-flood", "cpu", "Many full TLS handshakes; the server pays the asymmetric crypto each time (THC-SSL-DOS class)."},
}

func resilienceAttackNames() []string {
	names := make([]string, len(resilienceAttacks))
	for i, a := range resilienceAttacks {
		names[i] = a.name
	}
	return names
}

func resilienceAttackDefOf(name string) resilienceAttackDef {
	for _, a := range resilienceAttacks {
		if a.name == name {
			return a
		}
	}
	return resilienceAttackDef{name: name}
}

// resilienceAttackSpec is where and how one attack runs. Its ports are the
// benchmark servers' listeners; its paths are the routes all of them serve.
type resilienceAttackSpec struct {
	name     string
	port     int
	path     string
	conns    int
	tls      bool
	needH2C  bool
	needTLS  bool
	needWS   bool
	nofile   bool
	init     bool
	duration float64 // seconds; 0 uses knobs.Duration
	settle   bool
}

func resilienceSpecFor(name string, k *ResilienceKnobs) (resilienceAttackSpec, bool) {
	s := resilienceAttackSpec{name: name, port: resilienceHTTPPort, path: resilienceLivenessPath,
		conns: k.Conns, settle: true}
	body := func() { s.path = resilienceBodyPath }
	parser := func() { s.path = resilienceParsePath; s.conns = k.DecompConns }
	switch name {
	case "slow-body", "huge-chunk":
		body()
	case "slow-headers", "keepalive-hoard":
	case "slow-read":
		s.path = resilienceLargePath
	case "content-length-prealloc", "expect-100-continue", "chunk-size-overflow",
		"trailer-flood", "chunk-extension-flood":
		body()
	case "tiny-chunk-flood", "large-upload":
		body()
		s.conns = k.DecompConns
	case "decompression-bomb", "decomp-codec-bypass", "hashdos", "json-nesting-bomb",
		"multipart-flood", "json-bignum":
		parser()
	case "redos-headers", "header-bomb", "header-count-flood", "duplicate-header-merge",
		"pipelining-flood", "qvalue-cpu-bomb", "cookie-flood", "percent-decode-quadratic":
		s.conns = k.DecompConns
	case "range-bomb":
		s.path = resilienceLargePath
		s.conns = k.DecompConns
	case "abort-storm":
		s.conns = k.AbortConns
		s.nofile, s.init, s.settle = true, true, false
	case "fd-exhaustion":
		s.conns = k.FDConns
		s.nofile = true
		s.duration = k.FDHold
	case "continuation-flood", "hpack-bomb", "rapid-reset", "madeyoureset",
		"settings-flood", "ping-flood", "empty-frame-flood", "window-stall":
		s.port = resilienceH2CPort
		s.conns = k.H2Conns
		s.needH2C = true
		if name == "window-stall" {
			s.path = resilienceLargePath
		}
	case "ws-giant-frame", "ws-fragment-bomb", "ws-deflate-bomb", "ws-pong-flood":
		s.path = "/ws"
		s.conns = k.WSConns
		s.needWS = true
	case "tls-handshake-flood":
		s.port = resilienceTLSPort
		s.conns = k.TLSConns
		s.tls, s.needTLS = true, true
	default:
		return s, false
	}
	return s, true
}

// classifyResilience sets the verdict and passed from the attack's signals,
// as HttpArena's resilience_results.py does.
func classifyResilience(r *ResilienceResult) {
	if r.Verdict == "skipped" {
		return
	}
	if r.Error != "" {
		r.Verdict, r.Passed = "error", boolPtr(false)
		return
	}
	if r.Client != nil && r.Client.EndpointMissing != 0 {
		r.Verdict, r.Passed = "no-endpoint", nil
		return
	}
	if r.OOMKilled || (r.ExitCode != nil && *r.ExitCode == 137) {
		r.Verdict, r.Passed = "oom-killed", boolPtr(false)
		return
	}
	if !r.Running {
		r.Verdict, r.Passed = "crashed", boolPtr(false)
		return
	}
	if r.Attack == "fd-exhaustion" {
		if !r.Recovered {
			r.Verdict, r.Passed = "hung", boolPtr(false)
		} else if r.ServerCPUCores >= 0.5 {
			r.Verdict, r.Passed = "degraded", boolPtr(true)
		} else {
			r.Verdict, r.Passed = "survived", boolPtr(true)
		}
		return
	}
	failFrac := 0.0
	if r.LivenessTotal > 0 {
		failFrac = float64(r.LivenessTotal-r.LivenessOK) / float64(r.LivenessTotal)
	}
	if failFrac > 0.5 {
		if !r.Recovered {
			r.Verdict, r.Passed = "hung", boolPtr(false)
		} else {
			r.Verdict, r.Passed = "degraded", boolPtr(true)
		}
		return
	}
	r.Verdict, r.Passed = "survived", boolPtr(true)
}

func boolPtr(b bool) *bool { return &b }

// resilienceScore is survived=1, degraded=1/2, the rest 0; no-endpoint and
// skipped attacks are not counted, as in HttpArena.
func resilienceScore(rs []ResilienceResult) (passed float64, total int) {
	for _, r := range rs {
		if r.Verdict == "no-endpoint" || r.Verdict == "skipped" {
			continue
		}
		total++
		switch r.Verdict {
		case "survived":
			passed++
		case "degraded":
			passed += 0.5
		}
	}
	return passed, total
}

func resilienceKnobsFromEnv() ResilienceKnobs {
	k := ResilienceKnobs{
		Duration:    envFloat("RES_DURATION", 45),
		MinDuration: envFloat("RES_MIN_DURATION", 8),
		Settle:      envFloat("RES_SETTLE", 6),
		Recovery:    envFloat("RES_RECOVERY", 15),
		Memory:      envString("RES_MEM", "4g"),
		Nofile:      envInt("RES_NOFILE", 4096),
		Conns:       envInt("RES_CONNS", 32768),
		H2Conns:     envInt("RES_H2_CONNS", 32768),
		DecompConns: envInt("RES_DECOMP_CONNS", 32768),
		WSConns:     envInt("RES_WS_CONNS", 32768),
		TLSConns:    envInt("RES_TLS_CONNS", 4000),
		AbortConns:  envInt("RES_ABORT_CONNS", 256),
		FDHold:      envFloat("RES_FD_HOLD", 20),
		BodySize:    envInt64("RES_BODY_SIZE", 104857600),
		Drip:        envFloat("RES_DRIP", 1),
		DripBytes:   envInt("RES_DRIP_BYTES", 256),
		BombSize:    envInt("RES_BOMB_SIZE", 1073741824),
		HashdosKeys: envInt("RES_HASHDOS_KEYS", 100000),
		JSONDepth:   envInt("RES_JSON_DEPTH", 100000),
		Multipart:   envInt("RES_MULTIPART_PARTS", 50000),
		RedosPad:    envInt("RES_REDOS_PAD", 4000),
		StallStream: envInt("RES_STALL_STREAMS", 64),
		CLDeclare:   envInt64("RES_CL_DECLARE", 2147483648),
		ChunkExt:    envInt("RES_CHUNK_EXT_SIZE", 4096),
		ChunkCount:  envInt("RES_CHUNK_COUNT", 500000),
		HeaderValue: envInt("RES_HEADER_VALUE_SIZE", 1048576),
		HeaderCount: envInt("RES_HEADER_COUNT", 50000),
		DupHeaders:  envInt("RES_DUP_HEADERS", 20000),
		Pipeline:    envInt("RES_PIPELINE_DEPTH", 10000),
		UploadSize:  envInt64("RES_UPLOAD_SIZE", 2147483648),
		QValue:      envInt("RES_QVALUE_COUNT", 600),
		CookiePairs: envInt("RES_COOKIE_PAIRS", 1000),
		Percent:     envInt("RES_PERCENT_COUNT", 2000),
		Range:       envInt("RES_RANGE_COUNT", 1000),
		Bignum:      envInt("RES_BIGNUM_DIGITS", 100000),
		WSFrameLen:  envUint64("RES_WS_FRAME_LEN", 9223372036854775552),
		WSFragSize:  envInt("RES_WS_FRAG_SIZE", 4096),
	}
	k.FDConns = envInt("RES_FD_CONNS", k.Nofile*2)
	return k
}

func envString(name, def string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return def
}

func envFloat(name string, def float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(os.Getenv(name)), 64)
	if err != nil {
		return def
	}
	return v
}

func envInt(name string, def int) int {
	v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(name)))
	if err != nil {
		return def
	}
	return v
}

func envInt64(name string, def int64) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(os.Getenv(name)), 10, 64)
	if err != nil {
		return def
	}
	return v
}

func envUint64(name string, def uint64) uint64 {
	v, err := strconv.ParseUint(strings.TrimSpace(os.Getenv(name)), 10, 64)
	if err != nil {
		return def
	}
	return v
}

func seconds(v float64) time.Duration { return time.Duration(v * float64(time.Second)) }

// parseMemBytes reads a Docker memory value such as 4g or 512m.
func parseMemBytes(s string) int64 {
	s = strings.ToLower(strings.TrimSpace(s))
	mult := int64(1)
	switch {
	case strings.HasSuffix(s, "g"):
		mult, s = 1<<30, strings.TrimSuffix(s, "g")
	case strings.HasSuffix(s, "m"):
		mult, s = 1<<20, strings.TrimSuffix(s, "m")
	case strings.HasSuffix(s, "k"):
		mult, s = 1<<10, strings.TrimSuffix(s, "k")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 {
		return 0
	}
	return int64(f * float64(mult))
}

// resilienceCPUs picks one physical core and its SMT sibling for the server,
// one for the backends, and the rest for the attack client.
func resilienceCPUs(m Machine) (server, backend, attack string) {
	if m.CPUs > 0 && len(m.Cores) >= 2 {
		used := map[int]bool{}
		for _, c := range m.Cores[0] {
			used[c] = true
		}
		for _, c := range m.Cores[1] {
			used[c] = true
		}
		var rest []int
		for c := 0; c < m.CPUs; c++ {
			if !used[c] {
				rest = append(rest, c)
			}
		}
		return formatCPUList(m.Cores[0]), formatCPUList(m.Cores[1]), formatCPUList(rest)
	}
	n := m.CPUs
	if n <= 0 {
		return "", "", ""
	}
	if n == 1 {
		return "0", "0", "0"
	}
	if n == 2 {
		return "0", "0", "1"
	}
	var rest []int
	for i := 2; i < n; i++ {
		rest = append(rest, i)
	}
	return "0", "1", formatCPUList(rest)
}

func pinCPUs(set string) []string {
	if set == "" {
		return nil
	}
	return []string{"--cpuset-cpus", set}
}

// runResilience runs the resilience attacks against the benchmark servers.
func runResilience(ctx context.Context, args []string) error {
	if runtime.GOOS != "linux" {
		return errors.New("resilience attacks need Linux with host networking")
	}
	flags := flag.NewFlagSet("fitbench resilience", flag.ContinueOnError)
	h := &harness{images: map[string]string{}}
	serverList := flags.String("servers", "nginx,caddy,traefik,envoy,gately,fit", "the servers to attack")
	attackList := flags.String("attacks", "", "the attacks to run, comma-separated; empty for every attack")
	serverCPUs := flags.String("server-cpus", "", "the server's CPUs, as in 0,8; one core and its sibling when empty")
	backendCPUs := flags.String("backend-cpus", "", "the backends' CPUs when empty")
	attackCPUs := flags.String("attack-cpus", "", "the attack client's CPUs when empty")
	flags.StringVar(&h.baseImage, "base-image", "ubuntu:24.04", "the image fit, the backends and the attack client run on")
	for _, s := range servers {
		if !s.fit {
			flags.StringVar(new(string), s.name+"-image", s.image, "the "+s.name+" image")
		}
	}
	out := flags.String("out", "", "where to write the results; bench/results/resilience-<time>/results.json when empty")
	rootDir := flags.String("root", "", "the fit repository; the module go finds when empty")
	binDir := flags.String("bin", "", "a directory with fit, idleconn and resilienceattacker already built, for a host without Go")
	if err := flags.Parse(args); err != nil {
		return err
	}
	for _, s := range servers {
		if f := flags.Lookup(s.name + "-image"); f != nil {
			h.images[s.name] = f.Value.String()
		}
	}
	var err error
	if h.servers, err = pick(*serverList, servers, func(s server) string { return s.name }); err != nil {
		return err
	}
	var attacks []resilienceAttackDef
	if *attackList == "" {
		attacks = resilienceAttacks
	} else {
		names, err := pickNames(*attackList, resilienceAttackNames())
		if err != nil {
			return err
		}
		for _, name := range names {
			attacks = append(attacks, resilienceAttackDefOf(name))
		}
	}
	knobs := resilienceKnobsFromEnv()
	root := *rootDir
	if root == "" {
		if root, err = moduleRoot(); err != nil {
			return err
		}
	}
	h.bench = filepath.Join(root, "bench")
	h.work = filepath.Join(h.bench, ".work")
	h.data = filepath.Join(h.work, "data")
	if *out == "" {
		*out = filepath.Join(h.bench, "results", "resilience-"+time.Now().UTC().Format("20060102-150405"), "results.json")
	}
	info, err := docker(ctx, "info", "--format", "{{.NCPU}} {{.Architecture}}")
	if err != nil {
		return err
	}
	var ncpu int
	var arch string
	if _, err := fmt.Sscan(info, &ncpu, &arch); err != nil {
		return fmt.Errorf("docker info: %q: %v", info, err)
	}
	h.netArgs, h.serverHost = []string{"--network", "host"}, "127.0.0.1"
	h.machine, _ = detectMachine(os.DirFS("/"), os.Getpagesize())
	if h.machine.CPUs == 0 {
		h.machine.CPUs = ncpu
	}
	serverSet, backendSet, attackSet := resilienceCPUs(h.machine)
	if serverSet == "" {
		serverSet = "0"
		backendSet = "0"
		attackSet = "0"
	}
	if *serverCPUs != "" {
		serverSet = *serverCPUs
	}
	if *backendCPUs != "" {
		backendSet = *backendCPUs
	}
	if *attackCPUs != "" {
		attackSet = *attackCPUs
	}
	h.serverCPUs, h.backendCPUs = pinCPUs(serverSet), pinCPUs(backendSet)
	serverWorkers, backendWorkers := cpusetCount(serverSet), cpusetCount(backendSet)
	if serverWorkers == 0 {
		serverWorkers = ncpu
	}
	if backendWorkers == 0 {
		backendWorkers = ncpu
	}
	if err := os.MkdirAll(h.work, 0o755); err != nil {
		return err
	}
	if *binDir != "" {
		if err := h.copyResilienceTools(*binDir); err != nil {
			return err
		}
	} else {
		if err := h.buildResilienceTools(ctx, root, arch); err != nil {
			return err
		}
	}
	top := max(knobs.Conns, knobs.H2Conns, knobs.DecompConns, knobs.WSConns, knobs.TLSConns, knobs.AbortConns, knobs.FDConns)
	aligned := alignedFor(top, 0, serverWorkers, 0, 0, h.machine.Somaxconn)
	vars := map[string]string{
		"{{BACKEND}}": resilienceBackendAddr, "{{WSBACKEND}}": resilienceWSBackend,
		"{{CACHEBACKEND}}": resilienceCacheAddr, "{{WORKERS}}": strconv.Itoa(serverWorkers),
		"{{BACKEND_WORKERS}}":         strconv.Itoa(backendWorkers),
		"{{BACKEND_CONNS}}":           strconv.Itoa(aligned.BackendConns),
		"{{BACKEND_IDLE_PER_WORKER}}": strconv.Itoa(aligned.IdlePerWorker),
		"{{BACKLOG}}":                 strconv.Itoa(aligned.Backlog),
		"{{WORKER_CONNECTIONS}}":      strconv.Itoa(aligned.WorkerConnections),
		"{{APIBODY}}":                 apiBody, "{{APIPOSTREPLY}}": apiPostReply,
	}
	for name, addr := range map[string]string{"BACKEND": resilienceBackendAddr, "WSBACKEND": resilienceWSBackend} {
		host, port, _ := net.SplitHostPort(addr)
		vars["{{"+name+"_HOST}}"], vars["{{"+name+"_PORT}}"] = host, port
	}
	if err := h.renderConfigsWithCert(vars); err != nil {
		return err
	}
	report := ResilienceReport{
		Started: time.Now().UTC(),
		Host:    map[string]string{"os": runtime.GOOS, "docker_cpus": strconv.Itoa(ncpu), "docker_arch": arch},
		Params: ResilienceParams{
			ServerCPUs: serverSet, BackendCPUs: backendSet, AttackCPUs: attackSet,
			Attacks: func() []string {
				names := make([]string, len(attacks))
				for i, a := range attacks {
					names[i] = a.name
				}
				return names
			}(),
			Knobs: knobs,
		},
	}
	if m := h.machine; m.CPUs > 0 {
		report.Host["model_name"] = m.Model
		report.Host["cpus"] = strconv.Itoa(m.CPUs)
		report.Host["cores"] = strconv.Itoa(m.CoreCount)
		report.Host["threads_per_core"] = strconv.Itoa(m.ThreadsPerCore)
		report.Host["memory"] = fmt.Sprintf("%d", m.MemBytes)
		report.Host["port_range"] = fmt.Sprintf("%d-%d", m.PortLo, m.PortHi)
		report.Host["somaxconn"] = strconv.Itoa(m.Somaxconn)
	}
	if out, err := exec.CommandContext(ctx, "uname", "-sr").Output(); err == nil {
		report.Host["kernel"] = strings.TrimSpace(string(out))
	}
	cleanup(false)
	defer cleanup(false)
	// The server configs mount the static volume; it can be empty here.
	if _, err := docker(ctx, "volume", "create", wwwVolume); err != nil {
		return err
	}
	if err := h.writeResilienceVendor(ctx); err != nil {
		return err
	}
	step("starting the resilience backend")
	if err := h.startIdleconn(ctx, backendName, h.backendCPUs, "-serve-sink", ":9000"); err != nil {
		return err
	}
	if err := resilienceWaitHTTP(ctx, "http://"+resilienceBackendAddr+resilienceLivenessPath, 15*time.Second); err != nil {
		return fmt.Errorf("the resilience backend: %v", err)
	}
	step("starting the WebSocket backend")
	if err := h.startIdleconn(ctx, wsBackendName, h.backendCPUs, "-serve-ws", ":9001"); err != nil {
		return err
	}
	if err := resilienceWaitTCP(ctx, resilienceWSBackend, 15*time.Second); err != nil {
		return fmt.Errorf("the WebSocket backend: %v", err)
	}
	for _, s := range h.servers {
		for _, a := range attacks {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			r := h.runResilienceAttack(ctx, s, a, &knobs, attackSet)
			report.Results = append(report.Results, r)
			printResilienceResult(r)
		}
	}
	report.Finished = time.Now().UTC()
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(*out, append(data, '\n'), 0o644); err != nil {
		return err
	}
	printResilienceSummary(h.servers, report.Results)
	fmt.Println("results written to", *out)
	return nil
}

func printResilienceResult(r ResilienceResult) {
	name := fmt.Sprintf("%-8s %-24s", r.Server, r.Attack)
	switch {
	case r.Verdict == "skipped":
		fmt.Printf("    %s skipped: %s\n", name, r.Skipped)
	case r.Error != "":
		fmt.Printf("    %s error: %s\n", name, r.Error)
	default:
		recovery := "-"
		if r.Recovered && r.RecoverySeconds != nil {
			recovery = fmt.Sprintf("%.1fs", *r.RecoverySeconds)
		} else if !r.Recovered {
			recovery = "dead"
		}
		est, reaped := int64(-1), int64(-1)
		if r.Client != nil {
			est, reaped = r.Client.Established, r.Client.Reaped
		}
		fmt.Printf("    %s %-12s peak %6.1f MiB  live %3d/%-3d  rec %-5s  cpu %.2f  client %d/%d\n",
			name, r.Verdict, float64(r.PeakMemBytes)/(1<<20), r.LivenessOK, r.LivenessTotal,
			recovery, r.ServerCPUCores, est, reaped)
	}
}

// writeResilienceVendor puts the 300 KiB static vendor asset the static-
// capable servers serve in the shared www volume. It is the file behind
// /proxy/vendor.js; Traefik, Envoy and Gately proxy that path to the sink.
func (h *harness) writeResilienceVendor(ctx context.Context) error {
	_, err := docker(ctx, "run", "--rm", "-v", wwwVolume+":/srv/www", h.baseImage, "sh", "-c",
		"mkdir -p /srv/www/proxy && head -c 307200 /dev/zero | tr '\\0' a > /srv/www/proxy/vendor.js")
	return err
}

func printResilienceSummary(servers []server, results []ResilienceResult) {
	fmt.Printf("\n%-8s %8s %8s %9s %8s %6s %5s\n", "server", "score", "survived", "degraded", "failed", "skip", "no-end")
	for _, s := range servers {
		var rs []ResilienceResult
		for _, r := range results {
			if r.Server == s.name {
				rs = append(rs, r)
			}
		}
		passed, total := resilienceScore(rs)
		var survived, degraded, failed, skipped, noEnd int
		for _, r := range rs {
			switch r.Verdict {
			case "survived":
				survived++
			case "degraded":
				degraded++
			case "no-endpoint":
				noEnd++
			case "skipped":
				skipped++
			default:
				failed++
			}
		}
		fmt.Printf("%-8s %5.1f/%-3d %8d %8d %8d %6d %5d\n", s.name, passed, total, survived, degraded, failed, skipped, noEnd)
	}
}

func resilienceWaitHTTP(ctx context.Context, url string, timeout time.Duration) error {
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		resp, err := client.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("%s did not answer 200 within %s", url, timeout)
}

func resilienceWaitTCP(ctx context.Context, addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
		if err == nil {
			c.Close()
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("%s did not accept within %s", addr, timeout)
}

// resilienceLivenessProbe probes the server once a second during an attack.
type resilienceLivenessProbe struct {
	url    string
	client *http.Client
	total  atomic.Int64
	ok     atomic.Int64
	cancel context.CancelFunc
	done   chan struct{}
}

func newResilienceLiveness(url string) *resilienceLivenessProbe {
	p := &resilienceLivenessProbe{url: url, client: &http.Client{Timeout: 2 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true}}, done: make(chan struct{})}
	return p
}

func (p *resilienceLivenessProbe) start() {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	go func() {
		defer close(p.done)
		for {
			p.probe(ctx)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}()
}

func (p *resilienceLivenessProbe) probe(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return
	}
	resp, err := p.client.Do(req)
	if ctx.Err() != nil {
		if resp != nil {
			resp.Body.Close()
		}
		return
	}
	p.total.Add(1)
	if err == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			p.ok.Add(1)
		}
	}
}

func (p *resilienceLivenessProbe) stop() {
	if p.cancel != nil {
		p.cancel()
		<-p.done
	}
}

// resilienceSampler keeps the highest memory.current seen during an attack.
type resilienceSampler struct {
	max    atomic.Int64
	cancel context.CancelFunc
	done   chan struct{}
}

func (h *harness) startResilienceSampler() *resilienceSampler {
	if h.serverCgroup == "" {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &resilienceSampler{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(s.done)
		for {
			if v, ok := h.resilienceCgroupInt("memory.current"); ok && v > s.max.Load() {
				s.max.Store(v)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(200 * time.Millisecond):
			}
		}
	}()
	return s
}

func (s *resilienceSampler) stop() int64 {
	if s == nil {
		return 0
	}
	s.cancel()
	<-s.done
	return s.max.Load()
}

func (h *harness) resilienceCgroupInt(name string) (int64, bool) {
	if h.serverCgroup == "" {
		return 0, false
	}
	data, err := os.ReadFile(filepath.Join(h.serverCgroup, name))
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	return v, err == nil
}

func (h *harness) resilienceMem(name string) int64 {
	if v, ok := h.resilienceCgroupInt(name); ok {
		return v
	}
	out, err := h.serverFile(context.Background(), name)
	if err != nil {
		return 0
	}
	v, _ := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
	return v
}

func (h *harness) resilienceContainerState(ctx context.Context) (running, oom bool, exitCode *int) {
	out, err := docker(ctx, "inspect", "--format", "{{.State.Running}}|{{.State.OOMKilled}}|{{.State.ExitCode}}", serverName)
	if err != nil {
		return false, false, nil
	}
	parts := strings.Split(strings.TrimSpace(out), "|")
	if len(parts) != 3 {
		return false, false, nil
	}
	running = parts[0] == "true"
	oom = parts[1] == "true"
	if n, err := strconv.Atoi(parts[2]); err == nil {
		exitCode = &n
	}
	return running, oom, exitCode
}

func (h *harness) resilienceRecovery(ctx context.Context, max float64) (float64, bool) {
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	start := time.Now()
	deadline := start.Add(seconds(max))
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return 0, false
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+h.serverHost+":"+strconv.Itoa(resilienceHTTPPort)+resilienceLivenessPath, nil)
		resp, err := client.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return time.Since(start).Seconds(), true
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return 0, false
}

func (h *harness) runResilienceAttack(ctx context.Context, s server, def resilienceAttackDef, k *ResilienceKnobs, attackCPUs string) ResilienceResult {
	r := ResilienceResult{Server: s.name, Attack: def.name, Resource: def.resource, Description: def.description}
	spec, ok := resilienceSpecFor(def.name, k)
	if !ok {
		r.Error = "unknown attack"
		classifyResilience(&r)
		return r
	}
	r.DurationSeconds = k.Duration
	if spec.duration > 0 {
		r.DurationSeconds = spec.duration
	}
	r.MemLimitBytes = parseMemBytes(k.Memory)
	skip := func(reason string) ResilienceResult {
		r.Verdict, r.Skipped = "skipped", reason
		return r
	}
	if !s.servesProtocol("http/1.1") {
		return skip(s.name + " has no HTTP/1.1 listener")
	}
	if spec.needH2C && !s.servesProtocol("h2c") {
		return skip(s.name + " has no h2c listener")
	}
	if spec.needTLS && !s.servesProtocol("https/1.1") {
		return skip(s.name + " has no TLS listener")
	}
	if spec.needWS && !slices.Contains(s.idle, "ws") {
		return skip(s.name + " has no WebSocket listener")
	}
	if spec.nofile {
		r.Nofile = k.Nofile
	}
	spec.path = resiliencePathFor(s, def.name, spec)

	_, _ = docker(ctx, "rm", "-f", "-v", serverName)
	defer func() {
		_, _ = docker(context.Background(), "rm", "-f", "-v", serverName)
		h.serverCgroup = ""
	}()
	o := startOptions{memory: k.Memory, init: spec.init}
	if spec.nofile {
		o.nofile = strconv.Itoa(k.Nofile) + ":" + strconv.Itoa(k.Nofile)
	}
	if err := h.startWith(ctx, s, serverName, h.serverCPUs, o); err != nil {
		r.Error = err.Error()
		classifyResilience(&r)
		return r
	}
	h.serverCgroup = findCgroup(ctx, serverName)
	if err := resilienceWaitHTTP(ctx, "http://"+h.serverHost+":"+strconv.Itoa(resilienceHTTPPort)+resilienceLivenessPath, 30*time.Second); err != nil {
		logs, _ := docker(context.Background(), "logs", "--tail", "20", serverName)
		r.Error = fmt.Sprintf("server did not come up: %v; its last logs:\n%s", err, strings.TrimSpace(logs))
		classifyResilience(&r)
		return r
	}
	time.Sleep(time.Second)

	r.BaselineMem = h.resilienceMem("memory.current")
	duration := seconds(k.Duration)
	if spec.duration > 0 {
		duration = seconds(spec.duration)
	}
	h2cPort, tlsPort := 0, 0
	if s.servesProtocol("h2c") {
		h2cPort = resilienceH2CPort
	}
	if s.servesProtocol("https/1.1") {
		tlsPort = resilienceTLSPort
	}
	args := []string{
		"--attack", spec.name, "--host", "127.0.0.1", "--port", strconv.Itoa(spec.port),
		"--path", spec.path, "--body-path", resilienceBodyPath, "--large-path", resilienceLargePath,
		"--conns", strconv.Itoa(spec.conns), "--duration", strconv.FormatFloat(duration.Seconds(), 'f', -1, 64),
		"--body-size", strconv.FormatInt(k.BodySize, 10),
		"--drip-interval", strconv.FormatFloat(k.Drip, 'f', -1, 64),
		"--drip-bytes", strconv.Itoa(k.DripBytes),
		"--bomb-size", strconv.Itoa(k.BombSize),
		"--hashdos-keys", strconv.Itoa(k.HashdosKeys),
		"--json-depth", strconv.Itoa(k.JSONDepth),
		"--multipart-parts", strconv.Itoa(k.Multipart),
		"--redos-pad", strconv.Itoa(k.RedosPad),
		"--stall-streams", strconv.Itoa(k.StallStream),
		"--cl-declare", strconv.FormatInt(k.CLDeclare, 10),
		"--chunk-ext-size", strconv.Itoa(k.ChunkExt),
		"--chunk-count", strconv.Itoa(k.ChunkCount),
		"--header-value-size", strconv.Itoa(k.HeaderValue),
		"--header-count", strconv.Itoa(k.HeaderCount),
		"--dup-headers", strconv.Itoa(k.DupHeaders),
		"--pipeline-depth", strconv.Itoa(k.Pipeline),
		"--upload-size", strconv.FormatInt(k.UploadSize, 10),
		"--qvalue-count", strconv.Itoa(k.QValue),
		"--cookie-pairs", strconv.Itoa(k.CookiePairs),
		"--percent-count", strconv.Itoa(k.Percent),
		"--range-count", strconv.Itoa(k.Range),
		"--bignum-digits", strconv.Itoa(k.Bignum),
		"--ws-frame-len", strconv.FormatUint(k.WSFrameLen, 10),
		"--ws-frag-size", strconv.Itoa(k.WSFragSize),
		"--tls-port", strconv.Itoa(tlsPort), "--h2c-port", strconv.Itoa(h2cPort),
	}
	if spec.tls {
		args = append(args, "--tls")
	}
	attacker, err := exec.LookPath(filepath.Join(h.work, "resilienceattacker"))
	if err != nil {
		attacker = filepath.Join(h.work, "resilienceattacker")
	}
	cmdArgs := args
	if taskset, err := exec.LookPath("taskset"); err == nil && attackCPUs != "" {
		cmdArgs = append([]string{"-c", attackCPUs, attacker}, args...)
		attacker = taskset
	}
	cmd := exec.CommandContext(ctx, attacker, cmdArgs...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	liveness := newResilienceLiveness("http://" + h.serverHost + ":" + strconv.Itoa(resilienceHTTPPort) + resilienceLivenessPath)
	sampler := h.startResilienceSampler()
	cpuStart, cpuStartOK := h.serverCPU(ctx)
	attackStart := time.Now()
	if err := cmd.Start(); err != nil {
		sampler.stop()
		r.Error = "attack client: " + err.Error()
		classifyResilience(&r)
		return r
	}
	liveness.start()
	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	lastPeak := int64(-1)
	lastGrow := time.Now()
	killed := false
	var waitErr error
selectLoop:
	for {
		select {
		case waitErr = <-waitCh:
			break selectLoop
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			waitErr = <-waitCh
			break selectLoop
		case <-ticker.C:
			elapsed := time.Since(attackStart)
			running, _, _ := h.resilienceContainerState(ctx)
			if !running {
				killed = true
				if err := huntResilienceAttack(cmd, waitCh); err != nil {
					waitErr = err
				}
				break selectLoop
			}
			peak := samplerValue(sampler)
			if v := h.resilienceMem("memory.peak"); v > peak {
				peak = v
			}
			if peak > lastPeak {
				lastPeak, lastGrow = peak, time.Now()
			}
			if spec.settle && elapsed >= seconds(k.MinDuration) && time.Since(lastGrow) >= seconds(k.Settle) &&
				liveness.total.Load() > 0 && liveness.total.Load() == liveness.ok.Load() {
				killed = true
				if err := huntResilienceAttack(cmd, waitCh); err != nil {
					waitErr = err
				}
				break selectLoop
			}
		}
	}
	attackWall := time.Since(attackStart).Seconds()
	liveness.stop()
	sampledPeak := sampler.stop()
	if waitErr != nil && !killed && ctx.Err() == nil {
		// The client failing is not the server failing; keep the server's
		// signals, as HttpArena does.
		r.ClientError = strings.TrimSpace(stderr.String())
	}
	var client resilienceClient
	if data := bytes.TrimSpace(stdout.Bytes()); len(data) > 0 {
		if line := data[bytes.LastIndexByte(data, '\n')+1:]; len(line) > 0 {
			_ = json.Unmarshal(line, &client)
		}
	}
	if client.Attack != "" {
		r.Client = &client
	}
	running, oom, exitCode := h.resilienceContainerState(ctx)
	r.Running, r.OOMKilled, r.ExitCode = running, oom, exitCode
	if cpuEnd, ok := h.serverCPU(ctx); ok && cpuStartOK && attackWall > 0 {
		r.ServerCPUCores = max(0, (cpuEnd-cpuStart).Seconds()/attackWall)
	}
	if ps := cmd.ProcessState; ps != nil && attackWall > 0 {
		r.ClientCPUCores = ps.UserTime().Seconds() + ps.SystemTime().Seconds()
		r.ClientCPUCores /= attackWall
	}
	peak := h.resilienceMem("memory.peak")
	if sampledPeak > peak {
		peak = sampledPeak
	}
	if oom && r.MemLimitBytes > 0 && peak < r.MemLimitBytes {
		peak = r.MemLimitBytes
	}
	r.PeakMemBytes = peak
	if running {
		if rec, ok := h.resilienceRecovery(ctx, k.Recovery); ok {
			r.Recovered, r.RecoverySeconds = true, &rec
		}
	}
	r.LivenessOK, r.LivenessTotal = int(liveness.ok.Load()), int(liveness.total.Load())
	classifyResilience(&r)
	return r
}

// resiliencePathFor sends HTTPArena's server-level pipelining flood to the
// bench's direct /fixed answer where a server has it; /proxy would put every
// pipelined request through the backend too. Servers without /fixed
// (Traefik, Gately) keep their proxy path.
func resiliencePathFor(s server, attack string, spec resilienceAttackSpec) string {
	if attack == "pipelining-flood" && slices.Contains(s.scenarios, "fixed") {
		return resilienceFixedPath
	}
	return spec.path
}

func samplerValue(s *resilienceSampler) int64 {
	if s == nil {
		return 0
	}
	return s.max.Load()
}

func huntResilienceAttack(cmd *exec.Cmd, waitCh <-chan error) error {
	if cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
	}
	select {
	case err := <-waitCh:
		return err
	case <-time.After(5 * time.Second):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return <-waitCh
	}
}
