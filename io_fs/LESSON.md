# io/fs: One Interface for Every File Tree

> Go version used: `go1.26.3`. Everything in the example works on Go 1.20+ (`io/fs`, `os.DirFS` and `testing/fstest` arrived in Go 1.16; `fs.SkipAll` in Go 1.20).

## Why learn this

`io/fs` is the file-system version of `io.Reader`: a tiny interface that lets the same code read files from many places.

- Serving static files or templates from `embed.FS` in production and from `os.DirFS("web")` while developing (ties back to `embed-demo` and `text_template`)
- Unit-testing file-processing code with an in-memory `fstest.MapFS` instead of temp directories
- Walking a project tree (linters, code generators, backup tools) with `fs.WalkDir`
- Reading files inside a zip (`*zip.Reader` implements `fs.FS`) with the same code

Docs: https://pkg.go.dev/io/fs · https://pkg.go.dev/testing/fstest · https://pkg.go.dev/os#DirFS

## Core concepts

### 1. The interface is one method

```go
type FS interface {
    Open(name string) (File, error)
}
```

An `fs.File` only needs `Stat`, `Read` and `Close`. Directories are files too; a directory file should also implement `fs.ReadDirFile`.
`io/fs` is **read-only**: there is no write, create or remove in the interface.

### 2. Names are not OS paths

A valid name (`fs.ValidPath`) is:

- slash-separated **on every OS**, including Windows (`docs/guide.md`, never `docs\guide.md`)
- unrooted: no leading `/`
- no `.` or `..` elements and no trailing `/`; the root itself is `"."`

So build names with `path.Join` or plain `"/"`, never `filepath.Join`. Convert at the boundary with `filepath.ToSlash` / `filepath.FromSlash`.
`os.DirFS` converts names with `filepath.Localize` internally, which on Windows rejects `\` and `:`, so a `filepath.Join` result fails there.

### 3. Optional interfaces and helper fallbacks

Implementations can add faster methods: `ReadFileFS`, `ReadDirFS`, `StatFS`, `GlobFS`, `SubFS` (and `ReadLinkFS` since Go 1.25).
Always call the package helpers (`fs.ReadFile`, `fs.ReadDir`, `fs.Stat`, `fs.Glob`, `fs.Sub`) instead of the methods: each helper does a type assertion for the optional interface and, if it is missing, falls back to `Open` + `Read`/`ReadDir`/`Stat`.
Same pattern as `io.Copy` checking for `WriterTo`/`ReaderFrom` (see `io_reader_writer`). A wrapper type that only has `Open` hides the optional methods of what it wraps, which is correct but may be slower.

### 4. `fs.WalkDir`

- Visits entries in **lexical order**, so output is deterministic (it reads each directory with `ReadDir`, which returns sorted entries).
- Callback `func(path string, d fs.DirEntry, err error) error`. If the root cannot be opened, it is called once with `d == nil` and `err != nil`.
- Return `fs.SkipDir` from a directory to skip it (from a file: skip the rest of that directory); return `fs.SkipAll` to stop. Both make `WalkDir` return `nil`; any other error stops the walk and is returned.
- `fs.DirEntry` comes from `ReadDir`, so `d.Name()`/`d.IsDir()` are cheap; `d.Info()` may need an extra `stat`. That is why it is faster than the older `filepath.Walk`.

### 5. `fs.Glob` and `fs.Sub`

- `fs.Glob` uses `path.Match` syntax: `*` never crosses `/`, and **there is no `**`** (it behaves like `*`). The only error is `path.ErrBadPattern`.
- `fs.Sub(fsys, "src")` returns an FS rooted at `src`; names inside it cannot climb out with `..` because they are not valid names.

### 6. Testing: `fstest.MapFS` and `fstest.TestFS`

- `MapFS` is a `map[string]*MapFile`; parent directories are synthesized automatically.
- `fstest.TestFS(fsys, expected...)` exercises an implementation (Open, ReadDir with different `n`, Stat, Glob, Sub, Seek, ReadAt...) and checks the expected files exist. Run it on every custom `fs.FS` you write.

### 7. `os.DirFS`

`os.DirFS(dir)` adapts a real directory. It rejects invalid names with `fs.ErrInvalid`, but it **does not stop symlinks that point outside `dir`**. For untrusted trees use `os.Root` and `root.FS()` (Go 1.24+, see `os_root`).

## Example

`main.go` (run with `go run .`). The output is deterministic on Linux, macOS and Windows.

```go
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
```

Expected output:

```text
== 1. valid paths ==
"."                  ValidPath=true
"docs/guide.md"      ValidPath=true
"/docs"              ValidPath=false
"docs/"              ValidPath=false
"./docs"             ValidPath=false
"docs/../README.md"  ValidPath=false
"docs\\guide.md"     ValidPath=true
MapFS Open("/README.md"): open /README.md: file does not exist
Open("missing.txt"): open missing.txt: file does not exist | ErrNotExist: true
Open("docs\\guide.md") ErrNotExist: true

== 2. accept fs.FS ==
src/main.go: 1 line(s), "package main\n"

== 3. optional interfaces and fallbacks ==
MapFS: ReadFileFS=true ReadDirFS=true StatFS=true
countingFS: ReadFileFS = false
ReadFile="# demo\n" ReadDir=2 entries Stat size=6 -> Open called 3 times

== 4. fs.WalkDir ==
dir       .
skip dir  .git
file      README.md
dir       docs
dir       docs/api
file      docs/api/v1.md
file      docs/guide.md
dir       src
file      src/main.go
dir       src/util
file      src/util/str.go
file      src/util/str_test.go
skip dir  vendor
walk err: <nil>
first test file: src/util/str_test.go (err=<nil>)
callback: path="nope" d==nil:true err=open nope: file does not exist
walk err is ErrNotExist: true

== 5. fs.Glob and fs.Sub ==
Glob("*.md")    = [README.md]
Glob("*/*.md")  = [docs/guide.md]
Glob("**/*.go") = [src/main.go] (** is just *)
Glob("[") err   = syntax error in pattern
files in Sub(tree, "src"): [main.go util/str.go util/str_test.go]
Sub cannot escape: true

== 6. fstest.TestFS ==
countingFS ok: true
missing file  : expected but not found: docs/missing.md

== 7. os.DirFS ==
files: [a.txt sub/b.txt sub/deep/c.md]
sub/deep/c.md = "charlie"
DirFS Open("/a.txt") ErrInvalid: true
ReadFile("sub\\b.txt") fails: true
```

## Common pitfalls

1. **Using `filepath.Join` or a leading `/` for fs.FS names.** It works on Linux by accident and breaks on Windows (`sub\b.txt` is invalid for `os.DirFS` there, and just a different file name in `MapFS`). Use `path.Join` or `"/"`, and pass `"."` for the root.
2. **Expecting a specific error for an invalid name.** `os.DirFS` returns `fs.ErrInvalid`, but `fstest.MapFS` returns `fs.ErrNotExist` for the same `"/README.md"`. Check with `fs.ValidPath` yourself if the distinction matters, and use `errors.Is(err, fs.ErrNotExist)` for "missing".
3. **Treating `os.DirFS` as a sandbox, or `**` as recursive.** `os.DirFS` follows symlinks out of its root; use `os.Root`. `fs.Glob("**/*.go")` matches only one level; use `fs.WalkDir` plus `path.Match` for recursive matching.

## Exercise (no answer given)

Write `func FindTODOs(fsys fs.FS) ([]string, error)` that walks `fsys`, skips any directory whose name starts with `.` (but not the root `"."`!) and `vendor`, opens every `*.go` file, and returns entries like `src/main.go:12: TODO fix this` for each line containing `TODO`, sorted by path then line.

- Test it with a `fstest.MapFS`, including a file under `.git/` and one under `vendor/` that must be ignored.
- Then run it on `os.DirFS(".")` in this repo.
- Bonus: wrap the FS in a type that implements only `Open` and counts calls; how many `Open` calls does your function make, and why?

## References

- `io/fs` package: https://pkg.go.dev/io/fs
- `fs.WalkDir`: https://pkg.go.dev/io/fs#WalkDir
- `testing/fstest`: https://pkg.go.dev/testing/fstest
- `os.DirFS`: https://pkg.go.dev/os#DirFS
- `os.Root.FS`: https://pkg.go.dev/os#Root.FS
- Go 1.16 release notes (io/fs introduced): https://go.dev/doc/go1.16#fs
