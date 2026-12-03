package webdav

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lesismal/fit/medialib"
)

// TestLibraryFS checks the read-only tree a library is served as, below
// fib's Handler: every change refused, its files and directories opened,
// and the errors once the library is gone.
func TestLibraryFS(t *testing.T) {
	tl := newTestLibrary(t, "", copyTree(t, "../../medialib/testdata/lib"))
	l := &libraryFS{engine: tl.engine, name: "films"}
	ctx := context.Background()
	if err := l.Mkdir(ctx, "/x", 0o755); !errors.Is(err, os.ErrPermission) {
		t.Errorf("Mkdir: %v", err)
	}
	if err := l.RemoveAll(ctx, "/films"); !errors.Is(err, os.ErrPermission) {
		t.Errorf("RemoveAll: %v", err)
	}
	if err := l.Rename(ctx, "/films", "/f"); !errors.Is(err, os.ErrPermission) {
		t.Errorf("Rename: %v", err)
	}
	if _, err := l.OpenFile(ctx, "/films/bbb.jpg", os.O_RDWR, 0); !errors.Is(err, os.ErrPermission) {
		t.Errorf("OpenFile for writing: %v", err)
	}

	f, err := l.OpenFile(ctx, "/films/bbb.jpg", os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Write([]byte("x")); !errors.Is(err, os.ErrPermission) {
		t.Errorf("file Write: %v", err)
	}
	if _, err := f.Readdir(0); err == nil {
		t.Error("file Readdir: no error")
	}
	if fi, err := f.Stat(); err != nil || fi.Name() != "bbb.jpg" || fi.IsDir() {
		t.Errorf("file Stat: %v %v", fi, err)
	}

	d, err := l.OpenFile(ctx, "/films", os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Read(make([]byte, 1)); err == nil {
		t.Error("directory Read: no error")
	}
	if _, err := d.Write([]byte("x")); !errors.Is(err, os.ErrPermission) {
		t.Errorf("directory Write: %v", err)
	}
	if _, err := d.Seek(0, io.SeekStart); err != nil {
		t.Errorf("directory Seek: %v", err)
	}
	if fi, err := d.Stat(); err != nil || !fi.IsDir() {
		t.Errorf("directory Stat: %v %v", fi, err)
	}
	if err := d.Close(); err != nil {
		t.Error(err)
	}

	// A tree of a catalog with nothing in it, its items' roots none the
	// config lists, takes its root's time from the scan.
	scanned := time.Unix(1_700_000_000, 0)
	x := buildIndex(&medialib.Catalog{Scanned: scanned}, nil)
	if n := x.nodes["/"]; n == nil || !n.modTime.Equal(scanned) {
		t.Fatalf("root of an empty catalog: %+v", n)
	}
	if x := buildIndex(tl.lib.Catalog(), nil); x.nodes["/films/bbb.jpg"] == nil {
		t.Fatal("a tree of roots not listed lacks /films/bbb.jpg")
	}
	// Two roots holding the same paths: each is the first root's.
	two := newTestLibrary(t, "", copyTree(t, "../../medialib/testdata/lib"), copyTree(t, "../../medialib/testdata/lib"))
	roots := two.lib.Roots()
	x2 := buildIndex(two.lib.Catalog(), roots)
	if n := x2.nodes["/films/bbb.jpg"]; n == nil || n.file == nil || n.file.Root != roots[0] {
		t.Fatalf("/films/bbb.jpg of two roots: %+v", n)
	}

	medialib.Remove(tl.engine)
	if _, err := l.Stat(ctx, "/films"); !errors.Is(err, errLibraryNotReady) {
		t.Errorf("Stat once removed: %v", err)
	}
}

// TestLibraryFileErrors checks a file the scan found that now leads out of
// its root, answered 403, and one that is no longer a regular file,
// answered as an error rather than served.
func TestLibraryFileErrors(t *testing.T) {
	root := copyTree(t, "../../medialib/testdata/lib")
	tl := newTestLibrary(t, "", root)
	w, err := tl.load(t, `{"library": "films"}`)
	if err != nil {
		t.Fatal(err)
	}
	c := serve(t, asUser(w))

	outside := filepath.Join(t.TempDir(), "out.jpg")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	jpg := filepath.Join(root, "films", "bbb.jpg")
	if err := os.Remove(jpg); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, jpg); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	c.expect(403, "GET", "/media/films/bbb.jpg", nil, "")

	srt := filepath.Join(root, "films", "bbb.en.srt")
	if err := os.Remove(srt); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(srt, 0o755); err != nil {
		t.Fatal(err)
	}
	if resp, _ := c.do("GET", "/media/films/bbb.en.srt", nil, ""); resp.StatusCode < 400 {
		t.Fatalf("a directory where the file was: %d", resp.StatusCode)
	}
}

// TestLibraryOffloadNotReady checks the work offloaded once the library is
// gone: refused at once, not run on a pool there is no longer.
func TestLibraryOffloadNotReady(t *testing.T) {
	tl := newTestLibrary(t, "", copyTree(t, "../../medialib/testdata/lib"))
	w, err := tl.load(t, `{"library": "films", "prefix": "/media"}`)
	if err != nil {
		t.Fatal(err)
	}
	medialib.Remove(tl.engine)
	done := make(chan error, 1)
	w.settings.Offload(func(err error) { done <- err })
	select {
	case err := <-done:
		if !errors.Is(err, errLibraryNotReady) {
			t.Fatalf("%v", err)
		}
	case <-time.After(testTimeout):
		t.Fatal("the work was not called")
	}
}
