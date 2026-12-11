// Command io_fs demonstrates the io/fs abstraction: fs.FS and its optional
// interfaces, slash-separated "valid" paths, fs.WalkDir/Glob/Sub, error
// values, the interface-upgrade fast path, os.DirFS/os.CopyFS, and
// testing/fstest for in-memory file systems and conformance checks.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing/fstest"
)

// sample is an in-memory file system. Parent directories ("docs",
// "docs/api", "static") are synthesized by MapFS; they are not listed.
var sample = fstest.MapFS{
	"README.md":          {Data: []byte("# demo\n")},
	"config.json":        {Data: []byte(`{"debug":true}`)},
	"docs/intro.md":      {Data: []byte("intro")},
	"docs/api/users.md":  {Data: []byte("users api")},
	"docs/api/orders.md": {Data: []byte("orders api")},
	"static/app.js":      {Data: []byte("console.log(1)")},
	"static/.hidden":     {Data: []byte("secret")},
}

func part1Basics() {
	fmt.Println("== Part 1: fs.ReadFile, fs.ReadDir, fs.Stat ==")
	data, err := fs.ReadFile(sample, "docs/intro.md")
	fmt.Printf("ReadFile docs/intro.md: %q err=%v\n", data, err)

	entries, _ := fs.ReadDir(sample, ".")
	var names []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			name += "/"
		}
		names = append(names, name)
	}
	fmt.Println("ReadDir . (sorted by name):", names)

	info, _ := fs.Stat(sample, "docs")
	fmt.Printf("Stat docs: IsDir=%v (directory synthesized by MapFS)\n", info.IsDir())

	// Low-level: Open returns an fs.File that the caller must Close.
	f, _ := sample.Open("config.json")
	defer f.Close()
	b, _ := io.ReadAll(f)
	fmt.Printf("Open+ReadAll config.json: %s\n\n", b)
}

func part2ValidPath() {
	fmt.Println("== Part 2: fs.ValidPath (always '/', never OS-specific) ==")
	for _, p := range []string{
		".", "a/b.txt", "", "/a", "./a", "a/", "a//b", "a/../b", "..", `a\b`, `C:/x`,
	} {
		fmt.Printf("%-10q valid=%v\n", p, fs.ValidPath(p))
	}
	fmt.Println()
}

func part3Errors() {
	fmt.Println("== Part 3: errors are *fs.PathError wrapping sentinels ==")
	_, err := fs.ReadFile(sample, "nope.txt")
	fmt.Println("missing:", err)
	fmt.Println("  errors.Is(err, fs.ErrNotExist):", errors.Is(err, fs.ErrNotExist))
	var pe *fs.PathError
	if errors.As(err, &pe) {
		fmt.Printf("  PathError{Op:%q Path:%q}\n", pe.Op, pe.Path)
	}

	// MapFS does not validate names: an invalid path is simply "not found".
	// os.DirFS validates and returns fs.ErrInvalid (see Part 6).
	_, err = fs.ReadFile(sample, "/README.md")
	fmt.Println("MapFS leading slash:", err)
	fmt.Println("  errors.Is(err, fs.ErrInvalid):", errors.Is(err, fs.ErrInvalid))

	_, err = fs.ReadFile(sample, "docs")
	fmt.Println("read a directory:", err)
	fmt.Println()
}

func part4WalkGlobSub() {
	fmt.Println("== Part 4: fs.WalkDir, fs.Glob, fs.Sub ==")
	err := fs.WalkDir(sample, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err // error reading this path; returning it stops the walk
		}
		if d.IsDir() && path == "docs/api" {
			fmt.Println("  skip  ", path+"/")
			return fs.SkipDir // do not descend into this directory
		}
		if strings.HasPrefix(d.Name(), ".") {
			return nil // skip one file, keep walking
		}
		kind := "file"
		if d.IsDir() {
			kind = "dir "
		}
		fmt.Println("  "+kind+"  ", path)
		return nil
	})
	fmt.Println("walk err:", err)

	matches, _ := fs.Glob(sample, "docs/*/*.md")
	fmt.Println("Glob docs/*/*.md:", matches)
	matches, _ = fs.Glob(sample, "**/*.md")
	fmt.Println("Glob **/*.md:    ", matches, "(no recursive **)")

	docs, _ := fs.Sub(sample, "docs")
	data, _ := fs.ReadFile(docs, "api/users.md")
	fmt.Printf("Sub(docs) ReadFile api/users.md: %q\n", data)
	_, err = fs.ReadFile(docs, "../README.md")
	fmt.Println("Sub(docs) ReadFile ../README.md:", err)
	fmt.Println()
}

// countingFS records which methods fs.ReadFile ends up calling.
// Embedding fs.FS promotes only Open: optional methods such as ReadFile
// are hidden unless the wrapper defines them itself.
type countingFS struct {
	fs.FS
	opens, readFiles int
}

func (c *countingFS) Open(name string) (fs.File, error) {
	c.opens++
	return c.FS.Open(name)
}

// fastFS adds ReadFile, so fs.ReadFile uses it directly.
type fastFS struct{ *countingFS }

func (f fastFS) ReadFile(name string) ([]byte, error) {
	f.readFiles++
	return fs.ReadFile(f.countingFS.FS, name) // delegate to the inner FS
}

func part5Upgrade() {
	fmt.Println("== Part 5: optional interfaces (the upgrade pattern) ==")
	_, isRF := any(sample).(fs.ReadFileFS)
	fmt.Println("MapFS implements fs.ReadFileFS:", isRF)

	plain := &countingFS{FS: sample}
	_, isRF = any(plain).(fs.ReadFileFS)
	fmt.Println("wrapper with embedded fs.FS implements fs.ReadFileFS:", isRF)
	fs.ReadFile(plain, "README.md")
	fmt.Printf("plain wrapper: Open calls=%d ReadFile calls=%d (fallback: Open+Stat+Read)\n",
		plain.opens, plain.readFiles)

	fast := fastFS{&countingFS{FS: sample}}
	fs.ReadFile(fast, "README.md")
	fmt.Printf("fast wrapper:  Open calls=%d ReadFile calls=%d (fast path)\n\n",
		fast.opens, fast.readFiles)
}

// countMarkdown works on any fs.FS: MapFS in tests, os.DirFS or embed.FS in production.
func countMarkdown(fsys fs.FS) (int, error) {
	n := 0
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".md") {
			n++
		}
		return nil
	})
	return n, err
}

func part6DirFS() {
	fmt.Println("== Part 6: os.CopyFS and os.DirFS (same code, real disk) ==")
	dir, err := os.MkdirTemp("", "iofs-demo-")
	if err != nil {
		fmt.Println("MkdirTemp:", err)
		return
	}
	defer os.RemoveAll(dir)

	if err := os.CopyFS(dir, sample); err != nil {
		fmt.Println("CopyFS:", err)
		return
	}
	disk := os.DirFS(dir)

	nMem, _ := countMarkdown(sample)
	nDisk, _ := countMarkdown(disk)
	fmt.Printf("markdown files: MapFS=%d DirFS=%d\n", nMem, nDisk)

	// fs.FS paths use '/', even on Windows. Convert at the boundary.
	data, err := fs.ReadFile(disk, "docs/api/orders.md")
	fmt.Printf("DirFS ReadFile docs/api/orders.md: %q err=%v\n", data, err)
	osPath := filepath.Join(dir, filepath.FromSlash("docs/api/orders.md"))
	_, err = os.Stat(osPath)
	fmt.Println("os.Stat via filepath.FromSlash: err =", err)

	_, err = fs.ReadFile(disk, "/docs/intro.md")
	fmt.Println("DirFS leading slash: errors.Is(err, fs.ErrInvalid) =", errors.Is(err, fs.ErrInvalid))

	// On Linux a backslash is an ordinary file-name byte (ErrNotExist here); on
	// Windows os.DirFS rejects it (ErrInvalid). Either way it fails.
	_, err = fs.ReadFile(disk, `docs\api\orders.md`)
	fmt.Println("DirFS with backslashes: rejected =", err != nil)
	fmt.Println()
}

// brokenFS lies: its directory listing omits a file that Open can read.
type brokenFS struct{ fstest.MapFS }

func (b brokenFS) Open(name string) (fs.File, error) {
	if name == "ghost.txt" {
		return fstest.MapFS{"ghost.txt": {Data: []byte("boo")}}.Open(name)
	}
	return b.MapFS.Open(name)
}

func part7TestFS() {
	fmt.Println("== Part 7: fstest.TestFS conformance check ==")
	err := fstest.TestFS(sample, "README.md", "docs/api/users.md")
	fmt.Println("TestFS(sample):", err)

	err = fstest.TestFS(sample, "missing.md")
	fmt.Println("TestFS(sample, missing.md) failed:", err != nil)

	err = fstest.TestFS(brokenFS{fstest.MapFS{"a.txt": {Data: []byte("a")}}}, "ghost.txt")
	fmt.Println("TestFS(brokenFS) failed:", err != nil)
	if err != nil {
		lines := strings.Split(err.Error(), "\n")
		fmt.Println("  report:", lines[len(lines)-1])
	}
}

func main() {
	part1Basics()
	part2ValidPath()
	part3Errors()
	part4WalkGlobSub()
	part5Upgrade()
	part6DirFS()
	part7TestFS()
}
