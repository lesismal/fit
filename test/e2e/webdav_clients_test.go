//go:build !windows

package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestWebDAVClients runs real WebDAV clients against a running fit, behind
// basic_auth, under a prefix and in a user's own directory: litmus, every
// suite; rclone's webdav backend; and cadaver, scripted. It runs only with
// FIT_WEBDAV_CLIENTS=1 and the three on the PATH, as CI's webdav-clients job
// sets up.
func TestWebDAVClients(t *testing.T) {
	if os.Getenv("FIT_WEBDAV_CLIENTS") != "1" {
		t.Skip("set FIT_WEBDAV_CLIENTS=1, with litmus, rclone and cadaver on the PATH, to run real clients")
	}
	bins := map[string]string{}
	for _, name := range []string{"litmus", "rclone", "cadaver"} {
		p, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		bins[name] = p
	}
	_, addr := davFit(t, t.TempDir())
	for _, path := range []string{"/dav", "/home"} {
		base := "http://" + addr + path
		t.Run(strings.TrimPrefix(path, "/"), func(t *testing.T) {
			t.Run("litmus", func(t *testing.T) { runLitmus(t, bins["litmus"], base) })
			t.Run("rclone", func(t *testing.T) { runRclone(t, bins["rclone"], base) })
			t.Run("cadaver", func(t *testing.T) { runCadaver(t, bins["cadaver"], addr, base) })
		})
	}
}

// runClient runs a client with a deadline, in a home of its own, and returns
// its output.
func runClient(t *testing.T, home, stdin, bin string, env []string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = t.TempDir()
	cmd.Env = append(append(os.Environ(), "HOME="+home, "RCLONE_CONFIG="+filepath.Join(home, "rclone.conf")), env...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func runLitmus(t *testing.T, bin, base string) {
	for _, suite := range []string{"basic", "copymove", "props", "locks", "http"} {
		out, err := runClient(t, t.TempDir(), "", bin, []string{"TESTS=" + suite}, base+"/", davUser, davPassword)
		if err != nil || strings.Contains(out, "FAIL") || !strings.Contains(out, "summary for `"+suite+"'") {
			t.Errorf("litmus %s: %v\n%s", suite, err, out)
			continue
		}
		for _, line := range strings.Split(out, "\n") {
			if strings.Contains(line, "summary for") {
				t.Log(strings.TrimSpace(line))
			}
		}
	}
}

func runRclone(t *testing.T, bin, base string) {
	home := t.TempDir()
	obscured, err := runClient(t, home, "", bin, nil, "obscure", davPassword)
	if err != nil {
		t.Fatalf("rclone obscure: %v\n%s", err, obscured)
	}
	src := t.TempDir()
	big := make([]byte, 3<<20+17)
	_, _ = rand.Read(big)
	files := map[string][]byte{
		"a.txt":             []byte("a"),
		"empty":             nil,
		"space name.txt":    []byte("spaces"),
		"中文/名字.txt":         []byte("unicode"),
		"sub/big.bin":       big,
		"sub/deep/50%.html": []byte("<p>percent</p>"),
	}
	for name, data := range files {
		p := filepath.Join(src, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	remote := fmt.Sprintf(":webdav,url='%s/',user='%s',pass='%s':", base, davUser, strings.TrimSpace(obscured))
	rc := func(args ...string) string {
		t.Helper()
		args = append(args, "-q", "--retries=1", "--low-level-retries=1", "--timeout=30s", "--contimeout=10s")
		out, err := runClient(t, home, "", bin, nil, args...)
		if err != nil {
			t.Fatalf("rclone %s: %v\n%s", args[0], err, out)
		}
		return out
	}
	rc("copy", src, remote+"dst")
	rc("check", "--download", src, remote+"dst")
	var want []string
	for name := range files {
		want = append(want, name)
	}
	sort.Strings(want)
	listed := strings.Split(strings.TrimSpace(rc("lsf", "-R", "--files-only", remote+"dst")), "\n")
	sort.Strings(listed)
	if strings.Join(listed, "\n") != strings.Join(want, "\n") {
		t.Fatalf("listing:\n%s\nwant:\n%s", strings.Join(listed, "\n"), strings.Join(want, "\n"))
	}
	rc("copyto", remote+"dst/a.txt", remote+"dst/a-copy.txt")
	rc("moveto", remote+"dst/a.txt", remote+"dst/moved/a.txt")
	rc("move", remote+"dst/sub/deep", remote+"dst/deep-moved")
	if out := rc("cat", remote+"dst/deep-moved/50%.html"); out != "<p>percent</p>" {
		t.Fatalf("moved tree %q", out)
	}
	got := filepath.Join(t.TempDir(), "big")
	rc("copyto", remote+"dst/sub/big.bin", got)
	if data, err := os.ReadFile(got); err != nil || !bytes.Equal(data, big) {
		t.Fatalf("big file differs: %v", err)
	}
	rc("purge", remote+"dst")
}

func runCadaver(t *testing.T, bin, addr, base string) {
	home := t.TempDir()
	host := strings.Split(addr, ":")[0]
	if err := os.WriteFile(filepath.Join(home, ".netrc"), []byte("machine "+host+" login "+davUser+" password "+davPassword+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	local := t.TempDir()
	up := filepath.Join(local, "up.txt")
	if err := os.WriteFile(up, []byte("cadaver upload\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	down := filepath.Join(local, "down.txt")
	script := strings.Join([]string{
		"mkcol cad", "cd cad",
		"put " + up + " up.txt", "get up.txt " + down,
		"propset up.txt color red", "propget up.txt color",
		"lock up.txt", "discover up.txt", "unlock up.txt",
		"copy up.txt copy.txt", "move copy.txt moved.txt", "propget moved.txt color",
		"rm up.txt", "cd ..", "rmcol cad", "quit",
	}, "\n") + "\n"
	out, err := runClient(t, home, script, bin, nil, base+"/")
	if err != nil {
		t.Fatalf("cadaver: %v\n%s", err, out)
	}
	if data, err := os.ReadFile(down); err != nil || string(data) != "cadaver upload\n" {
		t.Fatalf("cadaver get %q %v\n%s", data, err, out)
	}
	for _, want := range []string{"Creating `cad': succeeded.", "Locking `up.txt': succeeded.", "Unlocking `up.txt': succeeded."} {
		if !strings.Contains(out, want) {
			t.Errorf("cadaver output lacks %q", want)
		}
	}
	if strings.Count(out, "Value of color is: red") != 2 || strings.Contains(out, "failed") || t.Failed() {
		t.Fatalf("cadaver output:\n%s", out)
	}
}
