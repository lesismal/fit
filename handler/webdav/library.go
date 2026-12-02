package webdav

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	fib "github.com/lesismal/fib"
	fibhttp "github.com/lesismal/fib/http"
	fibwebdav "github.com/lesismal/fib/webdav"

	"github.com/lesismal/fit/internal/dotfile"
	"github.com/lesismal/fit/medialib"
	"github.com/lesismal/fit/module"
)

// With library, the handler serves a media_library read-only: the files of
// its items that can be served, their renditions, audio, subtitles and
// posters, at their paths under their roots, the roots merged into one
// tree, for Infuse, Kodi, VLC and the like to browse and play. The tree is
// the library's catalog, not the disk: listings and PROPFINDs are answered
// from memory, without touching the disk, and change as each scan ends. A
// file is read on the library's file pool, opened as the vod handler opens
// one, refused when it leads out of its root or is no longer as the scan
// found it.

// libraryFS is fib's FileSystem of a library's catalog.
type libraryFS struct {
	engine *fib.Engine
	name   string

	lib atomic.Pointer[medialib.Library]
	mu  sync.Mutex
	idx atomic.Pointer[libraryIndex]
}

// libraryIndex is the tree of one catalog.
type libraryIndex struct {
	cat   *medialib.Catalog
	nodes map[string]*libraryNode
}

// libraryNode is a name of the tree: a file of the catalog, or a directory
// holding some.
type libraryNode struct {
	name    string // its base name, "/" for the root
	file    *medialib.File
	size    int64
	modTime time.Time
	// children are a directory's, sorted by name.
	children []*libraryNode
}

// errLibraryNotReady is a request before the library is loaded or its
// first scan has ended.
var errLibraryNotReady = errors.New("webdav: the media library is not loaded yet")

// library returns the library served, found once and kept until a reload
// removes it; nil while the config has none of its name.
func (l *libraryFS) library() *medialib.Library {
	if lib := l.lib.Load(); lib != nil && !lib.Removed() {
		return lib
	}
	lib := medialib.Lookup(l.engine, l.name)
	if lib != nil {
		l.lib.Store(lib)
	}
	return lib
}

// ready reports whether the library is loaded and scanned once.
func (l *libraryFS) ready() bool {
	lib := l.library()
	return lib != nil && !lib.Catalog().Scanned.IsZero()
}

// index returns the tree of the library's catalog, built once for each.
func (l *libraryFS) index() (*libraryIndex, error) {
	lib := l.library()
	if lib == nil {
		return nil, errLibraryNotReady
	}
	cat := lib.Catalog()
	if x := l.idx.Load(); x != nil && x.cat == cat {
		return x, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if x := l.idx.Load(); x != nil && x.cat == cat {
		return x, nil
	}
	x := buildIndex(cat, lib.Roots())
	l.idx.Store(x)
	return x, nil
}

// buildIndex makes the tree of cat: the files of the items that can be
// served, but their sidecars, at their paths under their roots. A path two
// roots hold is the first root's, in the order the config lists them, as
// an item's ID is.
func buildIndex(cat *medialib.Catalog, roots []string) *libraryIndex {
	rank := func(root string) int {
		if i := slices.Index(roots, root); i >= 0 {
			return i
		}
		return len(roots)
	}
	files := map[string]*medialib.File{}
	add := func(f *medialib.File) {
		if f == nil || strings.Trim(f.Path, "/") == "" {
			return
		}
		name := "/" + strings.Trim(f.Path, "/")
		if old := files[name]; old == nil || rank(f.Root) < rank(old.Root) {
			files[name] = f
		}
	}
	if cat != nil {
		for _, it := range cat.Items {
			if it.Error != "" {
				continue
			}
			for _, list := range [][]*medialib.Rendition{it.Renditions, it.Audio} {
				for _, r := range list {
					add(&r.File)
				}
			}
			for _, s := range it.Subtitles {
				add(&s.File)
			}
			add(it.Poster)
		}
	}
	x := &libraryIndex{cat: cat, nodes: map[string]*libraryNode{"/": {name: "/"}}}
	// The directories first, so that a name both a file and a directory
	// has is the directory's.
	for name, f := range files {
		for dir := path.Dir(name); ; dir = path.Dir(dir) {
			d := x.nodes[dir]
			if d == nil {
				d = &libraryNode{name: path.Base(dir)}
				x.nodes[dir] = d
			}
			if d.modTime.Before(f.ModTime) {
				d.modTime = f.ModTime
			}
			if dir == "/" {
				break
			}
		}
	}
	for name, f := range files {
		if x.nodes[name] == nil {
			x.nodes[name] = &libraryNode{name: path.Base(name), file: f, size: f.Size, modTime: f.ModTime}
		}
	}
	for name, n := range x.nodes {
		if name != "/" {
			parent := x.nodes[path.Dir(name)]
			parent.children = append(parent.children, n)
		}
	}
	for _, n := range x.nodes {
		slices.SortFunc(n.children, func(a, b *libraryNode) int { return strings.Compare(a.name, b.name) })
	}
	if root := x.nodes["/"]; root.modTime.IsZero() && cat != nil {
		root.modTime = cat.Scanned
	}
	return x
}

// node returns the node of name, os.ErrNotExist when there is none.
func (l *libraryFS) node(name string) (*libraryNode, error) {
	x, err := l.index()
	if err != nil {
		return nil, err
	}
	if name = path.Clean("/" + name); name != "/" {
		name = strings.TrimSuffix(name, "/")
	}
	n := x.nodes[name]
	if n == nil {
		return nil, os.ErrNotExist
	}
	return n, nil
}

func (l *libraryFS) Stat(_ context.Context, name string) (os.FileInfo, error) {
	n, err := l.node(name)
	if err != nil {
		return nil, err
	}
	return n.info(), nil
}

func (l *libraryFS) OpenFile(_ context.Context, name string, flag int, _ os.FileMode) (fibwebdav.File, error) {
	if flag&(os.O_WRONLY|os.O_RDWR|os.O_APPEND|os.O_CREATE|os.O_TRUNC) != 0 {
		return nil, os.ErrPermission
	}
	n, err := l.node(name)
	if err != nil {
		return nil, err
	}
	if n.file == nil {
		return &libraryDir{n: n}, nil
	}
	lib := l.library()
	if lib == nil {
		return nil, errLibraryNotReady
	}
	h, err := lib.OpenFile(n.file)
	switch {
	case errors.Is(err, medialib.ErrChanged), errors.Is(err, medialib.ErrRemoved):
		return nil, fmt.Errorf("%s changed since the library was scanned: %w", name, os.ErrNotExist)
	case errors.Is(err, medialib.ErrOutside):
		return nil, fmt.Errorf("%s: %w: %w", name, err, os.ErrPermission)
	case err != nil:
		return nil, err
	}
	return &libraryFile{File: h.OSFile(), n: n}, nil
}

func (l *libraryFS) Mkdir(context.Context, string, os.FileMode) error { return os.ErrPermission }

func (l *libraryFS) RemoveAll(context.Context, string) error { return os.ErrPermission }

func (l *libraryFS) Rename(context.Context, string, string) error { return os.ErrPermission }

// libraryInfo is a node's os.FileInfo.
type libraryInfo struct{ n *libraryNode }

func (n *libraryNode) info() os.FileInfo { return libraryInfo{n} }

func (i libraryInfo) Name() string       { return i.n.name }
func (i libraryInfo) Size() int64        { return i.n.size }
func (i libraryInfo) ModTime() time.Time { return i.n.modTime }
func (i libraryInfo) IsDir() bool        { return i.n.file == nil }
func (i libraryInfo) Sys() any           { return nil }
func (i libraryInfo) Mode() fs.FileMode {
	if i.IsDir() {
		return fs.ModeDir | 0o555
	}
	return 0o444
}

// libraryFile is a file of the tree opened: the file on the disk, which
// fib's SendFile sends, described as the catalog has it, so that its ETag is
// the one PROPFIND gave.
type libraryFile struct {
	*os.File
	n *libraryNode
}

func (f *libraryFile) Stat() (os.FileInfo, error) { return f.n.info(), nil }

func (f *libraryFile) Write([]byte) (int, error) { return 0, os.ErrPermission }

func (f *libraryFile) Readdir(int) ([]os.FileInfo, error) {
	return nil, fmt.Errorf("%s is not a directory", f.n.name)
}

// libraryDir is a directory of the tree opened.
type libraryDir struct {
	n   *libraryNode
	pos int
}

func (d *libraryDir) Read([]byte) (int, error)       { return 0, fmt.Errorf("%s is a directory", d.n.name) }
func (d *libraryDir) Write([]byte) (int, error)      { return 0, os.ErrPermission }
func (d *libraryDir) Seek(int64, int) (int64, error) { return 0, nil }
func (d *libraryDir) Close() error                   { return nil }
func (d *libraryDir) Stat() (os.FileInfo, error)     { return d.n.info(), nil }
func (d *libraryDir) Readdir(count int) ([]os.FileInfo, error) {
	rest := d.n.children[d.pos:]
	if count > 0 {
		if len(rest) == 0 {
			return nil, io.EOF
		}
		rest = rest[:min(count, len(rest))]
	}
	d.pos += len(rest)
	out := make([]os.FileInfo, len(rest))
	for i, n := range rest {
		out[i] = n.info()
	}
	return out, nil
}

// provisionLibrary sets the handler up to serve the library named by
// library, read-only.
func (w *WebDAV) provisionLibrary(ctx *module.Context, prefix string) error {
	if ctx.MediaLibrary(w.Library) == nil {
		return ctx.Errorf("library", "there is no media_library named %q", w.Library)
	}
	for _, p := range []struct {
		name string
		set  bool
	}{
		{"root", w.Root != ""},
		{"user_dirs", w.UserDirs},
		{"read_only_users", len(w.ReadOnlyUsers) > 0},
		{"write_users", len(w.WriteUsers) > 0},
		{"shared_locks", w.SharedLocks != nil},
		{"max_upload_bytes", w.MaxUploadBytes != 0},
		{"max_locks", w.MaxLocks != 0},
		{"max_lock_timeout", w.MaxLockTimeout != nil},
		{"disk_io_timeout", w.DiskIOTimeout != nil},
	} {
		if p.set {
			return ctx.Errorf(p.name, "does not apply with library, which is served read-only from the library's own file pool")
		}
	}
	w.libfs = &libraryFS{engine: ctx.Engine(), name: w.Library}
	share, err := takeShare(ctx.Engine(), "library:"+w.Library, nil, fibwebdav.DefaultMaxLocks)
	if err != nil {
		return err
	}
	w.share = share
	w.locks = share.locks
	w.settings = fibwebdav.Handler{
		Prefix:                prefix,
		MaxXMLBytes:           w.MaxXMLBytes,
		AllowPropfindInfinity: w.AllowPropfindInfinity,
		MaxPropfindResponses:  w.MaxPropfindResponses,
		NoListing:             w.Browse != nil && !*w.Browse,
		Hide:                  hider(w.Dotfiles == dotfile.Deny, false, false),
		Principal:             userOf,
		Logger: func(c *fibhttp.Context, err error) {
			log.Warnf("webdav %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		},
		Offload: w.libraryOffload(ctx.Graph()),
	}
	w.rw = w.handler(w.libfs, w.locks, true)
	w.ro = w.rw
	return nil
}

// libraryOffload is fib's Handler.Offload on the library's file pool, as
// the vod handler reads its files: the work is refused when the pool's
// queue is full or it waited past the library's file_timeout.
func (w *WebDAV) libraryOffload(graph module.Holder) func(work func(error)) {
	return func(work func(error)) {
		lib := w.libfs.library()
		if lib == nil {
			work(errLibraryNotReady)
			return
		}
		graph.Retain()
		ok := lib.Submit(func() {
			defer graph.Release()
			work(nil)
		}, func() {
			defer graph.Release()
			w.share.overloaded.Add(1)
			work(errPoolTimeout)
		})
		if !ok {
			graph.Release()
			w.share.overloaded.Add(1)
			work(errPoolFull)
		}
	}
}
