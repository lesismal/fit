package tracker

import (
	"errors"
	"net/http/httptest"
	"testing"
)

// TestAdminErrorStatus maps the role's errors to their status: 503 with
// Retry-After while it does not run, 500 for the others. The endpoints
// themselves are tested in package bittorrent, with both roles in one
// Admin API.
func TestAdminErrorStatus(t *testing.T) {
	for err, want := range map[error]int{ErrNotRunning: 503, errors.New("disk"): 500} {
		w := httptest.NewRecorder()
		adminError(w, err)
		if w.Code != want {
			t.Errorf("%v: %d, want %d", err, w.Code, want)
		}
		if (w.Header().Get("Retry-After") != "") != (want == 503) {
			t.Errorf("%v: Retry-After %q", err, w.Header().Get("Retry-After"))
		}
	}
}
