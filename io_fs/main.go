// Package main demonstrates io/fs: the read-only fs.FS abstraction, its
// slash-separated path rules (fs.ValidPath), fstest.MapFS as an in-memory
// file system for tests, fs.WalkDir/fs.Glob/fs.Sub, optional interfaces that
// helpers upgrade to (ReadFileFS), os.DirFS and Go 1.23 os.CopyFS, and
// verifying a custom implementation with fstest.TestFS.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"testing/fstest"
)

func main() {
	fsys := sampleFS()
	pathRules(fsys)
	walking(fsys)
	globAndSub(fsys)
	optionalInterfaces(fsys)
	sameCodeOnDisk(fsys)
	testFS(fsys)
}

// sampleFS builds an in-memory file system. MapFS keys are fs paths:
// slash-separated, no leading slash. Parent directories are synthesized.
func sampleFS() fstest.MapFS {
	return fstest.MapFS{
		"go.mod":                 {Data: []byte("module demo\n")},
		"cmd/app/main.go":        {Data: []byte("package main\n\nfunc main() {}\n")},
		"internal/db/db.go":      {Data: []byte("package db\n")},
		"internal/db/db_test.go": {Data: []byte("package db\n\n// test\n")},
		"testdata/big.txt":       {Data: []byte(strings.Repeat("x\n", 1000))},
		"README.md":              {Data: []byte("# demo\nline 2\n")},
	}
}

// 1. fs paths are not OS paths.
func pathRules(fsys fs.FS) {
	fmt.Println("== 1. fs.ValidPath rules ==")
	for _, p := range []string{".", "go.mod", "cmd/app", "/go.mod", "./go.mod", "cmd/../go.mod", "cmd/", `cmd\app`} {
		fmt.Printf("%-16q valid=%v\n", p, fs.ValidPath(p))
	}
	// MapFS does not validate names: an invalid path just is not a key.
	_, err := fsys.Open("/go.mod")
	fmt.Println("MapFS Open(\"/go.mod\"): ErrInvalid:", errors.Is(err, fs.ErrInvalid), "| ErrNotExist:", errors.Is(err, fs.ErrNotExist))
	_, err = fsys.Open("nope.txt")
	var pe *fs.PathError
	fmt.Println("Open(\"nope.txt\"): ErrNotExist:", errors.Is(err, fs.ErrNotExist), "| PathError.Op:", errors.As(err, &pe) && pe.Op == "open")
	fmt.Println()
}

// 2. WalkDir visits in lexical order and lets you prune with SkipDir.
func walking(fsys fs.FS) {
	fmt.Println("== 2. fs.WalkDir (skip testdata) ==")
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err // the error for p itself (e.g. unreadable dir)
		}
		if d.IsDir() && d.Name() == "testdata" {
			return fs.SkipDir
		}
		kind := "file"
		if d.IsDir() {
			kind = "dir "
		}
		fmt.Printf("%s %s\n", kind, p)
		return nil
	})
	fmt.Println("err:", err)
	fmt.Println()
}

// 3. Glob matches per path element; Sub re-roots a file system.
func globAndSub(fsys fs.FS) {
	fmt.Println("== 3. fs.Glob and fs.Sub ==")
	m, _ := fs.Glob(fsys, "*.go")
	fmt.Println(`Glob("*.go"):`, m)
	m, _ = fs.Glob(fsys, "*/*/*.go")
	fmt.Println(`Glob("*/*/*.go"):`, m)
	_, err := fs.Glob(fsys, "[")
	fmt.Println(`Glob("["):`, err)

	sub, _ := fs.Sub(fsys, "internal")
	names, _ := fs.Glob(sub, "db/*_test.go")
	fmt.Println(`Sub("internal") + Glob("db/*_test.go"):`, names)
	_, err = fs.ReadFile(sub, "../go.mod")
	fmt.Println(`ReadFile(sub, "../go.mod") ErrInvalid:`, errors.Is(err, fs.ErrInvalid))
	fmt.Println()
}

// countingFS wraps an fs.FS and only implements Open, hiding any optional
// interfaces (ReadFileFS, ReadDirFS, StatFS...) of the wrapped value.
type countingFS struct {
	fsys  fs.FS
	opens int
}

func (c *countingFS) Open(name string) (fs.File, error) {
	c.opens++
	return c.fsys.Open(name)
}

// readFileCounting adds the ReadFileFS fast path back.
type readFileCounting struct {
	countingFS
	reads int
}

func (r *readFileCounting) ReadFile(name string) ([]byte, error) {
	r.reads++
	return fs.ReadFile(r.fsys, name)
}

// 4. Helpers like fs.ReadFile check for optional interfaces first.
func optionalInterfaces(fsys fs.FS) {
	fmt.Println("== 4. Optional interfaces ==")
	c := &countingFS{fsys: fsys}
	b, _ := fs.ReadFile(c, "go.mod")
	fmt.Printf("Open-only wrapper: %q opens=%d\n", b, c.opens)

	r := &readFileCounting{countingFS: countingFS{fsys: fsys}}
	b, _ = fs.ReadFile(r, "go.mod")
	fmt.Printf("with ReadFile:     %q opens=%d reads=%d\n", b, r.opens, r.reads)

	_, isStat := fs.FS(c).(fs.StatFS)
	_, mapStat := fsys.(fs.StatFS)
	fmt.Println("wrapper is StatFS:", isStat, "| MapFS is StatFS:", mapStat)
	fmt.Println()
}

// lineCounts is ordinary application code written against fs.FS.
// It works unchanged on MapFS, os.DirFS, embed.FS, zip.Reader...
func lineCounts(fsys fs.FS, pattern string) (map[string]int, error) {
	out := map[string]int{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if ok, _ := path.Match(pattern, d.Name()); !ok {
			return nil
		}
		f, err := fsys.Open(p)
		if err != nil {
			return err
		}
		defer f.Close() // always close what Open returned
		n := 0
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			n++
		}
		out[p] = n
		return sc.Err()
	})
	return out, err
}

func printCounts(m map[string]int) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %-24s %d\n", k, m[k])
	}
}

// 5. The same function on memory and on disk (Go 1.23 os.CopyFS).
func sameCodeOnDisk(fsys fs.FS) {
	fmt.Println("== 5. Same code: MapFS vs os.DirFS ==")
	m, _ := lineCounts(fsys, "*.go")
	fmt.Println("MapFS:")
	printCounts(m)

	dir, err := os.MkdirTemp("", "iofs-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	if err := os.CopyFS(dir, fsys); err != nil {
		panic(err)
	}
	disk := os.DirFS(dir)
	m, _ = lineCounts(disk, "*.go")
	fmt.Println("os.DirFS (after os.CopyFS):")
	printCounts(m)

	// fs paths stay slash-separated even on Windows.
	_, err = fs.Stat(disk, "cmd/app/main.go")
	fmt.Println(`Stat("cmd/app/main.go") err:`, err)
	// os.DirFS validates names, unlike MapFS.
	_, err = disk.Open("/go.mod")
	fmt.Println(`DirFS Open("/go.mod"): ErrInvalid:`, errors.Is(err, fs.ErrInvalid))
	fmt.Println()
}

// 6. fstest.TestFS checks that an implementation behaves like an fs.FS.
func testFS(fsys fs.FS) {
	fmt.Println("== 6. fstest.TestFS ==")
	err := fstest.TestFS(&countingFS{fsys: fsys}, "go.mod", "cmd/app/main.go")
	fmt.Println("countingFS:", err)
	err = fstest.TestFS(fsys, "missing.go")
	fmt.Println("expect missing.go:", secondLine(err))
}

// secondLine returns the first detail line of a multi-line TestFS error.
func secondLine(err error) string {
	if err == nil {
		return "<nil>"
	}
	lines := strings.Split(err.Error(), "\n")
	if len(lines) < 2 {
		return lines[0]
	}
	return strings.TrimSpace(lines[1])
}
