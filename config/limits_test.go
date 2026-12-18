package config

import "testing"

// One connection's send queue is capped by default, and a config may move
// the cap.
func TestLimitsQueueBytes(t *testing.T) {
	var l Limits
	if got := l.QueueBytes(); got != DefaultMaxWriteQueueBytes {
		t.Errorf("default QueueBytes = %d, want %d", got, DefaultMaxWriteQueueBytes)
	}
	l.MaxWriteQueueBytes = 1 << 20
	if got := l.QueueBytes(); got != 1<<20 {
		t.Errorf("set QueueBytes = %d, want %d", got, 1<<20)
	}
}

// A streamed body's bound is its own field, else max_body_bytes where that
// is written, as configs written before the field keep it, else 1 GiB.
func TestLimitsStreamedBodyBytes(t *testing.T) {
	for _, tt := range []struct {
		body, streamed, want int64
	}{
		{0, 0, DefaultMaxStreamedBodyBytes},
		{1 << 20, 0, 1 << 20},
		{0, 4 << 30, 4 << 30},
		{32 << 20, 8 << 20, 8 << 20},
	} {
		l := Limits{MaxBodyBytes: tt.body, MaxStreamedBodyBytes: tt.streamed}
		if got := l.StreamedBodyBytes(); got != tt.want {
			t.Errorf("max_body_bytes %d, max_streamed_body_bytes %d: StreamedBodyBytes = %d, want %d", tt.body, tt.streamed, got, tt.want)
		}
	}
	if got := (Limits{}).BodyBytes(); got != DefaultMaxBodyBytes {
		t.Errorf("default BodyBytes = %d, want %d", got, DefaultMaxBodyBytes)
	}
	c, err := Load([]byte(`{"listeners": [{"name": "a", "address": ":1"}], "limits": {"max_streamed_body_bytes": 2147483648}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Limits.StreamedBodyBytes(); got != 2<<30 {
		t.Errorf("loaded StreamedBodyBytes = %d", got)
	}
	if _, err := Load([]byte(`{"listeners": [{"name": "a", "address": ":1"}], "limits": {"max_streamed_body_bytes": -1}}`)); err == nil {
		t.Error("a negative max_streamed_body_bytes was taken")
	}
}

func TestLimitsMaxChunks(t *testing.T) {
	c, err := Load([]byte(`{"listeners": [{"name": "a", "address": ":1"}], "limits": {"max_chunks": 1024}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Limits.MaxChunks; got != 1024 {
		t.Errorf("loaded max_chunks = %d, want 1024", got)
	}
	if _, err := Load([]byte(`{"listeners": [{"name": "a", "address": ":1"}], "limits": {"max_chunks": -1}}`)); err == nil {
		t.Error("a negative max_chunks was taken")
	}
}

func TestLimitsHTTP2(t *testing.T) {
	c, err := Load([]byte(`{"listeners": [{"name": "a", "address": ":1"}], "limits": {"max_http2_streams": 32, "http2_stream_reset_burst": 100, "http2_stream_reset_rate": 10}}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Limits.MaxHTTP2Streams != 32 || c.Limits.HTTP2StreamResetBurst != 100 || c.Limits.HTTP2StreamResetRate != 10 {
		t.Fatalf("loaded HTTP/2 limits = %d/%d/%d", c.Limits.MaxHTTP2Streams, c.Limits.HTTP2StreamResetBurst, c.Limits.HTTP2StreamResetRate)
	}
	if _, err := Load([]byte(`{"listeners": [{"name": "a", "address": ":1"}], "limits": {"max_http2_streams": -1}}`)); err == nil {
		t.Error("a negative max_http2_streams was taken")
	}
	if _, err := Load([]byte(`{"listeners": [{"name": "a", "address": ":1", "protocols": ["h2c"]}], "limits": {"http2_stream_reset_burst": -1}}`)); err != nil {
		t.Errorf("a negative reset burst, meaning no limit, was refused: %v", err)
	}
}
