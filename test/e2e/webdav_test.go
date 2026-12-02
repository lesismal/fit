//go:build !windows

package e2e

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	stdhttp "net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// The webdav handler's data plane through a running fit (rule 13): large
// bodies past and within the limits, slow clients both ways while others
// are served, and connections cut midway, over HTTP/1.1 and h2c, behind
// basic_auth. TestWebDAVClients runs litmus, rclone and cadaver against it.

const davUser, davPassword = "alice", "dav-e2e-password"

// davFit runs a fit serving root at /dav and a home per user under root's
// homes at /home, both behind basic_auth, uploads bounded to 16 MiB of a 32
// MiB body limit. It returns the listener's address.
func davFit(t *testing.T, root string) (*fit, string) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(davPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	homes := filepath.Join(root, "..", filepath.Base(root)+"-homes")
	if err := os.MkdirAll(homes, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(homes) })
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	auth := `"middleware": [{"module": "basic_auth", "params": {"users": [{"username": "` + davUser + `", "password_hash": ` + q(string(hash)) + `}]}}]`
	f, addrs := startFit(t, `{
  "limits": {"max_body_bytes": 33554432},
  "listeners": [{"name": "web", "address": "127.0.0.1:0", "protocols": ["http/1.1", "h2c"]}],
  "routes": [
    {"match": {"path": ["/dav", "/dav/*"]}, `+auth+`,
     "handler": {"module": "webdav", "params": {"root": `+q(root)+`, "max_upload_bytes": 16777216, "allow_propfind_infinity": true}}},
    {"match": {"path": ["/home", "/home/*"]}, `+auth+`,
     "handler": {"module": "webdav", "params": {"root": `+q(homes)+`, "user_dirs": true}}}
  ]
}`)
	return f, addrs["web"]
}

// davDo sends a request with the user's credentials and returns its status
// and body.
func davDo(t *testing.T, c *stdhttp.Client, method, url string, body io.Reader, header map[string]string) (int, []byte) {
	t.Helper()
	req, err := stdhttp.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth(davUser, davPassword)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("%s %s: reading the body: %v", method, url, err)
	}
	return resp.StatusCode, data
}

// noTemp waits until root holds none of the handler's temporary files.
func noTemp(t *testing.T, root string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var left []string
		_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err == nil && strings.HasPrefix(info.Name(), ".fib-webdav-") {
				left = append(left, p)
			}
			return nil
		})
		if len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("temporary files left: %v", left)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// onlyReader hides a reader's other methods, so that a request sent with it
// has no length and goes chunked.
type onlyReader struct{ io.Reader }

func TestWebDAVLargeBodies(t *testing.T) {
	root := t.TempDir()
	_, addr := davFit(t, root)
	big := make([]byte, 12<<20+5)
	_, _ = rand.Read(big)
	for _, h2c := range []bool{false, true} {
		c := client(h2c)
		c.Timeout = time.Minute
		url := fmt.Sprintf("http://%s/dav/big-%v.bin", addr, h2c)
		// Chunked on HTTP/1.1, with no length on h2c.
		if st, _ := davDo(t, c, "PUT", url, onlyReader{bytes.NewReader(big)}, nil); st != 201 {
			t.Fatalf("h2c=%v PUT 12 MiB: %d", h2c, st)
		}
		if st, body := davDo(t, c, "GET", url, nil, nil); st != 200 || !bytes.Equal(body, big) {
			t.Fatalf("h2c=%v GET: %d, %d bytes", h2c, st, len(body))
		}
		if st, body := davDo(t, c, "GET", url, nil, map[string]string{"Range": "bytes=10485760-10485775"}); st != 206 || !bytes.Equal(body, big[10<<20:10<<20+16]) {
			t.Fatalf("h2c=%v range: %d %x", h2c, st, body)
		}
		// Past max_upload_bytes: by its length, and streamed.
		over := make([]byte, 17<<20)
		if st, _ := davDo(t, c, "PUT", url, bytes.NewReader(over), nil); st != 413 {
			t.Fatalf("h2c=%v PUT past max_upload_bytes: %d", h2c, st)
		}
		if st, _ := davDo(t, c, "PUT", url, onlyReader{bytes.NewReader(over)}, nil); st != 413 {
			t.Fatalf("h2c=%v chunked PUT past max_upload_bytes: %d", h2c, st)
		}
		if st, body := davDo(t, c, "GET", url, nil, nil); st != 200 || !bytes.Equal(body, big) {
			t.Fatalf("h2c=%v the target changed: %d, %d bytes", h2c, st, len(body))
		}
		// A PROPFIND of a tree, and a copy of the big file.
		if st, _ := davDo(t, c, "COPY", url, nil, map[string]string{"Destination": url + ".copy"}); st != 201 {
			t.Fatalf("h2c=%v COPY: %d", h2c, st)
		}
		if st, body := davDo(t, c, "PROPFIND", fmt.Sprintf("http://%s/dav/", addr), nil, map[string]string{"Depth": "infinity"}); st != 207 || !bytes.Contains(body, []byte("big-"+fmt.Sprint(h2c)+".bin.copy")) {
			t.Fatalf("h2c=%v PROPFIND: %d %s", h2c, st, body)
		}
	}
	noTemp(t, root)
}

// TestWebDAVSlowClients checks that an upload and a download paced by slow
// clients complete whole, and that other requests are answered meanwhile.
func TestWebDAVSlowClients(t *testing.T) {
	root := t.TempDir()
	_, addr := davFit(t, root)
	big := make([]byte, 8<<20)
	_, _ = rand.Read(big)
	if err := os.WriteFile(filepath.Join(root, "big.bin"), big, 0o644); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	// A slow uploader: 2 MiB, 64 KiB every 20 ms.
	upload := make([]byte, 2<<20)
	_, _ = rand.Read(upload)
	wg.Add(1)
	go func() {
		defer wg.Done()
		pr, pw := io.Pipe()
		go func() {
			for off := 0; off < len(upload); off += 64 << 10 {
				if _, err := pw.Write(upload[off : off+64<<10]); err != nil {
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
			_ = pw.Close()
		}()
		c := client(false)
		c.Timeout = time.Minute
		if st, _ := davDo(t, c, "PUT", "http://"+addr+"/dav/slow-up.bin", onlyReader{pr}, nil); st != 201 {
			t.Errorf("slow upload: %d", st)
		}
	}()

	// A slow downloader on a connection of its own, with a small receive
	// buffer, taking 64 KiB every 20 ms for a while, then the rest.
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.(*net.TCPConn).SetReadBuffer(16 << 10)
	_ = conn.SetDeadline(time.Now().Add(time.Minute))
	req, _ := stdhttp.NewRequest("GET", "http://"+addr+"/dav/big.bin", nil)
	req.SetBasicAuth(davUser, davPassword)
	if err := req.Write(conn); err != nil {
		t.Fatal(err)
	}
	wg.Add(1)
	got := make(chan []byte, 1)
	go func() {
		defer wg.Done()
		resp, err := stdhttp.ReadResponse(bufioReader(conn), req)
		if err != nil {
			t.Errorf("slow download: %v", err)
			got <- nil
			return
		}
		defer resp.Body.Close()
		var buf bytes.Buffer
		for range 20 {
			if _, err := io.CopyN(&buf, resp.Body, 64<<10); err != nil {
				t.Errorf("slow download: %v", err)
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		_, _ = io.Copy(&buf, resp.Body)
		got <- buf.Bytes()
	}()

	// Meanwhile, others are served promptly.
	c := client(true)
	for i := range 20 {
		start := time.Now()
		if st, _ := davDo(t, c, "PROPFIND", "http://"+addr+"/dav/", nil, map[string]string{"Depth": "1"}); st != 207 {
			t.Fatalf("PROPFIND %d meanwhile: %d", i, st)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("PROPFIND %d meanwhile took %v", i, d)
		}
		time.Sleep(10 * time.Millisecond)
	}
	wg.Wait()
	if b := <-got; !bytes.Equal(b, big) {
		t.Fatalf("slow download: %d bytes, want the file's %d", len(b), len(big))
	}
	if b, err := os.ReadFile(filepath.Join(root, "slow-up.bin")); err != nil || !bytes.Equal(b, upload) {
		t.Fatalf("slow upload on disk: %d bytes, %v", len(b), err)
	}
	noTemp(t, root)
}

// TestWebDAVCutConnections checks that a connection cut midway, in an
// upload, a download or a PROPFIND, leaves the target as it was and no
// temporary file, and that fit goes on serving.
func TestWebDAVCutConnections(t *testing.T) {
	root := t.TempDir()
	f, addr := davFit(t, root)
	old := []byte("the old content")
	if err := os.WriteFile(filepath.Join(root, "f.txt"), old, 0o644); err != nil {
		t.Fatal(err)
	}
	big := make([]byte, 8<<20)
	_, _ = rand.Read(big)
	if err := os.WriteFile(filepath.Join(root, "big.bin"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "many"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range 3000 {
		if err := os.WriteFile(filepath.Join(root, "many", fmt.Sprintf("file-%04d.txt", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw := func(method, path, header string) net.Conn {
		t.Helper()
		conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
		auth := "Basic " + basicAuth(davUser, davPassword)
		if _, err := fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: %s\r\nAuthorization: %s\r\n%s\r\n", method, path, addr, auth, header); err != nil {
			t.Fatal(err)
		}
		return conn
	}

	// An upload cut after 1 MiB of 8, by its length and chunked.
	conn := raw("PUT", "/dav/f.txt", "Content-Length: 8388608\r\n")
	_, _ = conn.Write(make([]byte, 1<<20))
	time.Sleep(50 * time.Millisecond)
	_ = conn.Close()
	conn = raw("PUT", "/dav/f.txt", "Transfer-Encoding: chunked\r\n")
	_, _ = fmt.Fprintf(conn, "100000\r\n%s\r\n", make([]byte, 1<<20))
	time.Sleep(50 * time.Millisecond)
	_ = conn.Close()
	noTemp(t, root)
	if b, err := os.ReadFile(filepath.Join(root, "f.txt")); err != nil || !bytes.Equal(b, old) {
		t.Fatalf("the target after cut uploads: %q, %v", b, err)
	}

	// A download and a PROPFIND cut after their first bytes.
	for _, r := range []struct{ method, path, header string }{
		{"GET", "/dav/big.bin", ""},
		{"PROPFIND", "/dav/many/", "Depth: 1\r\n"},
	} {
		conn := raw(r.method, r.path, r.header)
		buf := make([]byte, 32<<10)
		if _, err := io.ReadAtLeast(conn, buf, len(buf)); err != nil {
			t.Fatalf("%s %s: %v", r.method, r.path, err)
		}
		_ = conn.Close()
	}

	// fit goes on: everything is served, whole.
	c := client(false)
	c.Timeout = time.Minute
	if st, body := davDo(t, c, "GET", "http://"+addr+"/dav/big.bin", nil, nil); st != 200 || !bytes.Equal(body, big) {
		t.Fatalf("GET after the cuts: %d, %d bytes", st, len(body))
	}
	if st, body := davDo(t, c, "PROPFIND", "http://"+addr+"/dav/many/", nil, map[string]string{"Depth": "1"}); st != 207 || bytes.Count(body, []byte("<D:response>")) != 3001 {
		t.Fatalf("PROPFIND after the cuts: %d, %d responses", st, bytes.Count(body, []byte("<D:response>")))
	}
	if st, _ := davDo(t, c, "PUT", "http://"+addr+"/dav/f.txt", strings.NewReader("new"), nil); st != 204 {
		t.Fatalf("PUT after the cuts: %d", st)
	}
	if s := f.stderr.String(); strings.Contains(s, "panic") || strings.Contains(s, "DATA RACE") {
		t.Fatalf("fit's output:\n%s", s)
	}
}

// TestWebDAVUserDirsThroughFit checks user_dirs behind basic_auth: the
// user's directory made on their first request, and a request without
// credentials refused by the middleware.
func TestWebDAVUserDirsThroughFit(t *testing.T) {
	root := t.TempDir()
	_, addr := davFit(t, root)
	c := client(false)
	if st, _ := davDo(t, c, "PUT", "http://"+addr+"/home/notes.txt", strings.NewReader("mine"), nil); st != 201 {
		t.Fatalf("PUT: %d", st)
	}
	if b, err := os.ReadFile(filepath.Join(root, "..", filepath.Base(root)+"-homes", davUser, "notes.txt")); err != nil || string(b) != "mine" {
		t.Fatalf("on disk: %q, %v", b, err)
	}
	resp, err := c.Get("http://" + addr + "/home/notes.txt")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("without credentials: %d", resp.StatusCode)
	}
}

func bufioReader(r io.Reader) *bufio.Reader { return bufio.NewReaderSize(r, 4<<10) }

func basicAuth(user, password string) string {
	return base64.StdEncoding.EncodeToString([]byte(user + ":" + password))
}
