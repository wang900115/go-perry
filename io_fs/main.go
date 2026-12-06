// Package main demonstrates io/fs: the one-method fs.FS interface, valid
// (slash-separated, unrooted) paths, optional capability interfaces with
// helper fallbacks, fs.WalkDir with SkipDir/SkipAll, fs.Glob and fs.Sub,
// testing/fstest.MapFS and fstest.TestFS, and os.DirFS on a real directory.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing/fstest"
)

// A small in-memory tree reused by most sections.
// MapFS creates parent directories implicitly ("docs", "src/util", ...).
var tree = fstest.MapFS{
	"README.md":            {Data: []byte("# demo\n")},
	"docs/guide.md":        {Data: []byte("guide\n")},
	"docs/api/v1.md":       {Data: []byte("v1\n")},
	"src/main.go":          {Data: []byte("package main\n")},
	"src/util/str.go":      {Data: []byte("package util\n")},
	"vendor/lib/lib.go":    {Data: []byte("package lib\n")},
	".git/HEAD":            {Data: []byte("ref: refs/heads/main\n")},
	"src/util/str_test.go": {Data: []byte("package util\n")},
}

func main() {
	validPaths()
	countLines(tree)
	capabilities()
	walk()
	globAndSub()
	testFS()
	dirFS()
}

// 1. fs.FS paths are slash-separated, unrooted, and never contain "." or ".."
// elements (except the root itself, "."). This holds on Windows too.
func validPaths() {
	fmt.Println("== 1. valid paths ==")
	for _, p := range []string{".", "docs/guide.md", "/docs", "docs/", "./docs", "docs/../README.md", `docs\guide.md`} {
		fmt.Printf("%-20q ValidPath=%v\n", p, fs.ValidPath(p))
	}
	// Invalid names are rejected, but WHICH error you get depends on the
	// implementation: MapFS says ErrNotExist, os.DirFS says ErrInvalid (see 7).
	_, err := tree.Open("/README.md")
	fmt.Println("MapFS Open(\"/README.md\"):", err)
	_, err = tree.Open("missing.txt")
	fmt.Println("Open(\"missing.txt\"):", err, "| ErrNotExist:", errors.Is(err, fs.ErrNotExist))
	// Backslash is just a byte in a file name; it is not a separator here.
	_, err = tree.Open(`docs\guide.md`)
	fmt.Println(`Open("docs\\guide.md") ErrNotExist:`, errors.Is(err, fs.ErrNotExist))
}

// 2. Code written against fs.FS works with any implementation:
// embed.FS, os.DirFS, fstest.MapFS, zip.Reader, or your own.
func countLines(fsys fs.FS) {
	fmt.Println("\n== 2. accept fs.FS ==")
	data, err := fs.ReadFile(fsys, "src/main.go")
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Printf("src/main.go: %d line(s), %q\n", strings.Count(string(data), "\n"), data)
}

// countingFS implements ONLY fs.FS (Open). It hides every optional interface
// of the wrapped FS, so helpers like fs.ReadFile must fall back to Open.
type countingFS struct {
	fsys  fs.FS
	opens int
}

func (c *countingFS) Open(name string) (fs.File, error) {
	c.opens++
	return c.fsys.Open(name)
}

// 3. fs.ReadFile / fs.ReadDir / fs.Stat / fs.Glob / fs.Sub first check for an
// optional interface (ReadFileFS, ReadDirFS, StatFS, GlobFS, SubFS) and only
// fall back to Open when it is missing.
func capabilities() {
	fmt.Println("\n== 3. optional interfaces and fallbacks ==")
	var fsys fs.FS = tree
	_, isReadFile := fsys.(fs.ReadFileFS)
	_, isReadDir := fsys.(fs.ReadDirFS)
	_, isStat := fsys.(fs.StatFS)
	fmt.Printf("MapFS: ReadFileFS=%v ReadDirFS=%v StatFS=%v\n", isReadFile, isReadDir, isStat)

	c := &countingFS{fsys: tree}
	var wrapped fs.FS = c
	_, isReadFile = wrapped.(fs.ReadFileFS)
	fmt.Println("countingFS: ReadFileFS =", isReadFile)

	data, _ := fs.ReadFile(c, "README.md")
	entries, _ := fs.ReadDir(c, "docs")
	info, _ := fs.Stat(c, "docs/guide.md")
	fmt.Printf("ReadFile=%q ReadDir=%d entries Stat size=%d -> Open called %d times\n",
		data, len(entries), info.Size(), c.opens)
}

// 4. fs.WalkDir visits entries in lexical order. Returning fs.SkipDir from a
// directory skips it; from a file it skips the rest of that file's directory.
// fs.SkipAll stops the whole walk. Both make WalkDir return nil.
func walk() {
	fmt.Println("\n== 4. fs.WalkDir ==")
	err := fs.WalkDir(tree, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err // could not read this directory
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "vendor") {
			fmt.Println("skip dir ", path)
			return fs.SkipDir
		}
		if d.IsDir() {
			fmt.Println("dir      ", path)
		} else {
			fmt.Println("file     ", path)
		}
		return nil
	})
	fmt.Println("walk err:", err)

	// Stop at the first _test.go file.
	var found string
	err = fs.WalkDir(tree, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, "_test.go") {
			found = path
			return fs.SkipAll
		}
		return nil
	})
	fmt.Printf("first test file: %s (err=%v)\n", found, err)

	// A missing root is reported to the callback once, with d == nil.
	err = fs.WalkDir(tree, "nope", func(path string, d fs.DirEntry, err error) error {
		fmt.Printf("callback: path=%q d==nil:%v err=%v\n", path, d == nil, err)
		return err
	})
	fmt.Println("walk err is ErrNotExist:", errors.Is(err, fs.ErrNotExist))
}

// 5. fs.Glob uses path.Match patterns, one directory level per '*'.
// There is no "**". fs.Sub re-roots an FS at a subdirectory.
func globAndSub() {
	fmt.Println("\n== 5. fs.Glob and fs.Sub ==")
	m1, _ := fs.Glob(tree, "*.md")
	m2, _ := fs.Glob(tree, "*/*.md")
	m3, _ := fs.Glob(tree, "**/*.go")
	_, err := fs.Glob(tree, "[")
	fmt.Println(`Glob("*.md")    =`, m1)
	fmt.Println(`Glob("*/*.md")  =`, m2)
	fmt.Println(`Glob("**/*.go") =`, m3, "(** is just *)")
	fmt.Println(`Glob("[") err   =`, err)

	src, err := fs.Sub(tree, "src")
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	var names []string
	fs.WalkDir(src, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, path)
		}
		return err
	})
	fmt.Println("files in Sub(tree, \"src\"):", names)
	_, err = src.Open("../README.md")
	fmt.Println("Sub cannot escape:", errors.Is(err, fs.ErrInvalid))
}

// 6. fstest.TestFS checks that an FS implementation behaves consistently
// (Open, ReadDir, Stat, Glob, Sub, seeking...) and that expected files exist.
func testFS() {
	fmt.Println("\n== 6. fstest.TestFS ==")
	c := &countingFS{fsys: tree}
	fmt.Println("countingFS ok:", fstest.TestFS(c, "README.md", "src/util/str.go") == nil)
	err := fstest.TestFS(tree, "docs/missing.md")
	lines := strings.Split(strings.TrimSpace(fmt.Sprint(err)), "\n")
	fmt.Println("missing file  :", strings.TrimSpace(lines[len(lines)-1]))
}

// 7. os.DirFS gives an fs.FS for a real directory. Names are still
// slash-separated on Windows; use filepath only for OS paths.
// Note: os.DirFS does NOT stop symlinks pointing outside the root
// (see os_root / os.Root.FS for that).
func dirFS() {
	fmt.Println("\n== 7. os.DirFS ==")
	dir, err := os.MkdirTemp("", "iofs-demo-")
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	defer os.RemoveAll(dir)

	for name, body := range map[string]string{
		"a.txt":         "alpha",
		"sub/b.txt":     "bravo",
		"sub/deep/c.md": "charlie",
	} {
		full := filepath.Join(dir, filepath.FromSlash(name)) // OS path
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, []byte(body), 0o644)
	}

	fsys := os.DirFS(dir)
	var files []string
	fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path) // always "/" separated
		}
		return err
	})
	sort.Strings(files)
	fmt.Println("files:", files)
	data, _ := fs.ReadFile(fsys, "sub/deep/c.md")
	fmt.Printf("sub/deep/c.md = %q\n", data)
	_, err = fsys.Open("/a.txt")
	fmt.Println(`DirFS Open("/a.txt") ErrInvalid:`, errors.Is(err, fs.ErrInvalid))
	// filepath.Join("sub", "b.txt") is `sub\b.txt` on Windows: not a valid
	// fs.FS name there (ErrInvalid), and a different file name on Linux
	// (ErrNotExist). Either way it fails. Use path.Join or plain "/".
	_, err = fs.ReadFile(fsys, `sub\b.txt`)
	fmt.Println(`ReadFile("sub\\b.txt") fails:`, err != nil)
}
