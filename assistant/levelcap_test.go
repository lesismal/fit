package assistant

import (
	"testing"

	"github.com/lesismal/fit/config"
)

// TestLevelCap: a user's level is the settings' bounded by LevelCap, as a
// manager's roles bound it (I148).
func TestLevelCap(t *testing.T) {
	s := &config.Assistant{DefaultLevel: config.AssistantPropose, Users: []config.AssistantUser{{Username: "ada", Level: config.AssistantRead},
		{Username: "dee", Level: config.AssistantWrite}}}
	a := &Assistant{enabled: true, o: Options{LevelCap: func(user string) string {
		switch user {
		case "bob":
			return config.AssistantRead
		case "dee":
			return config.AssistantApply
		}
		return config.AssistantWrite
	}}}
	for user, want := range map[string]string{"ada": config.AssistantRead, "bob": config.AssistantRead, "cy": config.AssistantPropose,
		"dee": config.AssistantApply} {
		if got := a.Level(s, user); got != want {
			t.Errorf("%s: %s", user, got)
		}
	}
	if got := (&Assistant{enabled: true}).Level(s, "cy"); got != config.AssistantPropose {
		t.Error(got)
	}
	// A write user's level is bounded by its cap, as apply's is: a
	// cluster-wide admin is capped at write, a role below it by less.
	if got := (&Assistant{enabled: true, o: Options{LevelCap: func(string) string { return config.AssistantWrite }}}).Level(s, "dee"); got != config.AssistantWrite {
		t.Errorf("a write user under a write cap: %s", got)
	}
}
