package medialib

import (
	"encoding/json"
	"testing"

	"github.com/lesismal/fib"
)

// What the vod handlers served, in a fit without them: none.
func TestServedStats(t *testing.T) {
	old := servedStats
	defer func() { servedStats = old }()
	SetServedStats(nil)
	if data, _ := json.Marshal(ServedStats(nil)); string(data) != "[]" {
		t.Errorf("without vod: %s", data)
	}
	SetServedStats(func(*fib.Engine) any { return []int{1} })
	if data, _ := json.Marshal(ServedStats(nil)); string(data) != "[1]" {
		t.Errorf("with a hook: %s", data)
	}
}
