package main

import (
	"fmt"
	"slices"
	"testing"
)

func TestClassifyResilience(t *testing.T) {
	ok := func(r ResilienceResult, wantVerdict string, wantPassed *bool) {
		t.Helper()
		classifyResilience(&r)
		gotPassed := "nil"
		if r.Passed != nil {
			gotPassed = fmt.Sprint(*r.Passed)
		}
		wantPassedText := "nil"
		if wantPassed != nil {
			wantPassedText = fmt.Sprint(*wantPassed)
		}
		if r.Verdict != wantVerdict || gotPassed != wantPassedText {
			t.Errorf("classify = %q/%s, want %q/%s", r.Verdict, gotPassed, wantVerdict, wantPassedText)
		}
	}
	truth, falsity := boolPtr(true), boolPtr(false)
	ok(ResilienceResult{Running: true, Recovered: true, LivenessOK: 20, LivenessTotal: 20}, "survived", truth)
	ok(ResilienceResult{Running: true, Recovered: true, LivenessOK: 0, LivenessTotal: 20}, "degraded", truth)
	ok(ResilienceResult{Running: true, LivenessOK: 0, LivenessTotal: 20}, "hung", falsity)
	code := 139
	ok(ResilienceResult{Running: false, ExitCode: &code}, "crashed", falsity)
	code = 137
	ok(ResilienceResult{Running: false, ExitCode: &code}, "oom-killed", falsity)
	ok(ResilienceResult{Running: false, OOMKilled: true}, "oom-killed", falsity)
	ok(ResilienceResult{Attack: "fd-exhaustion", Running: true, Recovered: true, LivenessOK: 2, LivenessTotal: 20, ServerCPUCores: 0.02}, "survived", truth)
	ok(ResilienceResult{Attack: "fd-exhaustion", Running: true, Recovered: true, ServerCPUCores: 0.95}, "degraded", truth)
	ok(ResilienceResult{Attack: "fd-exhaustion", Running: true, LivenessOK: 20, LivenessTotal: 20}, "hung", falsity)
	ok(ResilienceResult{Running: true, Client: &resilienceClient{EndpointMissing: 1}}, "no-endpoint", nil)
	ok(ResilienceResult{Error: "boom"}, "error", falsity)
	ok(ResilienceResult{Verdict: "skipped", Skipped: "no h2c"}, "skipped", nil)
}

func TestResilienceScore(t *testing.T) {
	got, total := resilienceScore([]ResilienceResult{
		{Verdict: "survived"},
		{Verdict: "degraded"},
		{Verdict: "hung"},
		{Verdict: "error"},
		{Verdict: "no-endpoint"},
		{Verdict: "skipped"},
	})
	if got != 1.5 || total != 4 {
		t.Errorf("score = %v/%d, want 1.5/4", got, total)
	}
}

func TestResilienceSpecs(t *testing.T) {
	k := resilienceKnobsFromEnv()
	k.Conns, k.DecompConns, k.H2Conns, k.WSConns, k.TLSConns, k.AbortConns, k.FDConns = 100, 101, 102, 103, 104, 105, 106
	k.FDHold = 7
	for _, tt := range []struct {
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
		duration float64
		settle   bool
	}{
		{"slow-body", resilienceHTTPPort, resilienceBodyPath, 100, false, false, false, false, false, false, 0, true},
		{"slow-headers", resilienceHTTPPort, resilienceLivenessPath, 100, false, false, false, false, false, false, 0, true},
		{"slow-read", resilienceHTTPPort, resilienceLargePath, 100, false, false, false, false, false, false, 0, true},
		{"decompression-bomb", resilienceHTTPPort, resilienceParsePath, 101, false, false, false, false, false, false, 0, true},
		{"redos-headers", resilienceHTTPPort, resilienceLivenessPath, 101, false, false, false, false, false, false, 0, true},
		{"range-bomb", resilienceHTTPPort, resilienceLargePath, 101, false, false, false, false, false, false, 0, true},
		{"window-stall", resilienceH2CPort, resilienceLargePath, 102, false, true, false, false, false, false, 0, true},
		{"ws-giant-frame", resilienceHTTPPort, "/ws", 103, false, false, false, true, false, false, 0, true},
		{"tls-handshake-flood", resilienceTLSPort, resilienceLivenessPath, 104, true, false, true, false, false, false, 0, true},
		{"abort-storm", resilienceHTTPPort, resilienceLivenessPath, 105, false, false, false, false, true, true, 0, false},
		{"fd-exhaustion", resilienceHTTPPort, resilienceLivenessPath, 106, false, false, false, false, true, false, 7, true},
	} {
		s, ok := resilienceSpecFor(tt.name, &k)
		if !ok {
			t.Errorf("%s: not a spec", tt.name)
			continue
		}
		if s.port != tt.port || s.path != tt.path || s.conns != tt.conns || s.tls != tt.tls ||
			s.needH2C != tt.needH2C || s.needTLS != tt.needTLS || s.needWS != tt.needWS ||
			s.nofile != tt.nofile || s.init != tt.init || s.duration != tt.duration || s.settle != tt.settle {
			t.Errorf("%s: %+v", tt.name, s)
		}
	}
	if _, ok := resilienceSpecFor("dheat", &k); ok {
		t.Error("dheat is not in this Go suite")
	}
	seen := map[string]bool{}
	for _, a := range resilienceAttacks {
		if seen[a.name] {
			t.Errorf("attack %s listed twice", a.name)
		}
		seen[a.name] = true
		if _, ok := resilienceSpecFor(a.name, &k); !ok {
			t.Errorf("%s has no spec", a.name)
		}
		if a.resource == "" || a.description == "" {
			t.Errorf("%s has no resource or description", a.name)
		}
	}
}

func TestResilienceCPUs(t *testing.T) {
	m := Machine{CPUs: 16}
	for i := 0; i < 8; i++ {
		m.Cores = append(m.Cores, []int{i, i + 8})
	}
	server, backend, attack := resilienceCPUs(m)
	if server != "0,8" || backend != "1,9" || attack != "2-7,10-15" {
		t.Errorf("split = %s / %s / %s", server, backend, attack)
	}
	server, backend, attack = resilienceCPUs(Machine{CPUs: 4})
	if server != "0" || backend != "1" || attack != "2-3" {
		t.Errorf("fallback = %s / %s / %s", server, backend, attack)
	}
	server, backend, attack = resilienceCPUs(Machine{CPUs: 1})
	if server != "0" || backend != "0" || attack != "0" {
		t.Errorf("one CPU = %s / %s / %s", server, backend, attack)
	}
}

func TestResiliencePathFor(t *testing.T) {
	spec := resilienceAttackSpec{path: "/proxy"}
	if got := resiliencePathFor(server{scenarios: []string{"fixed"}}, "pipelining-flood", spec); got != "/fixed" {
		t.Errorf("pipelining on a server with /fixed = %q, want /fixed", got)
	}
	if got := resiliencePathFor(server{scenarios: []string{"proxy"}}, "pipelining-flood", spec); got != "/proxy" {
		t.Errorf("pipelining on a proxy-only server = %q, want /proxy", got)
	}
	if got := resiliencePathFor(server{scenarios: []string{"fixed"}}, "slow-read", spec); got != "/proxy" {
		t.Errorf("another attack path = %q, want its spec path", got)
	}
}

func TestGoServersHaveMemoryLimit(t *testing.T) {
	for _, s := range servers {
		if s.name == "nginx" || s.name == "envoy" {
			continue
		}
		if !slices.Contains(s.env, "GOMEMLIMIT=2GiB") {
			t.Errorf("%s has no GOMEMLIMIT=2GiB: %v", s.name, s.env)
		}
	}
}

func TestParseMemBytes(t *testing.T) {
	for s, want := range map[string]int64{"4g": 4 << 30, "512m": 512 << 20, "2k": 2 << 10, "1024": 1024, "bad": 0} {
		if got := parseMemBytes(s); got != want {
			t.Errorf("parseMemBytes(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestResilienceKnobsFromEnv(t *testing.T) {
	t.Setenv("RES_DURATION", "12.5")
	t.Setenv("RES_NOFILE", "1000")
	t.Setenv("RES_CONNS", "1234")
	t.Setenv("RES_DRIP", "0.5")
	t.Setenv("RES_WS_FRAME_LEN", "9223372036854775552")
	// RES_FD_CONNS is not set: it is twice the nofile limit.
	t.Setenv("RES_FD_CONNS", "")
	t.Setenv("RES_RECOVERY", "")
	t.Setenv("RES_MEM", "")
	k := resilienceKnobsFromEnv()
	if k.Duration != 12.5 || k.Nofile != 1000 || k.Conns != 1234 || k.Drip != 0.5 ||
		k.FDConns != 2000 || k.WSFrameLen != 9223372036854775552 {
		t.Errorf("knobs %+v", k)
	}
	if k.Recovery != 15 || k.Memory != "4g" {
		t.Errorf("defaults %+v", k)
	}
}
