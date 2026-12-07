// Package main demonstrates the io/fs abstraction: a read-only, slash-separated
// file system interface implemented by os.DirFS, embed.FS, fstest.MapFS,
// os.Root.FS and your own types.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing/fstest"
)

func main() {
	// fstest.MapFS is an in-memory fs.FS: keys are slash-separated paths.
	// Parent directories are synthesized automatically.
	mem := fstest.MapFS{
		"go.mod":                 {Data: []byte("module demo\n")},
		"cmd/app/main.go":        {Data: []byte("package main\n")},
		"internal/db/db.go":      {Data: []byte("package db\n")},
		"internal/db/db_test.go": {Data: []byte("package db\n")},
		"static/css/site.css":    {Data: []byte("body{}\n")},
		"static/index.html":      {Data: []byte("<h1>hi</h1>\n")},
		"vendor/x/x.go":          {Data: []byte("package x\n")},
	}

	section("1. ReadFile / ReadDir / Stat")
	data, err := fs.ReadFile(mem, "static/index.html")
	fmt.Printf("ReadFile static/index.html -> %q err=%v\n", data, err)
	entries, _ := fs.ReadDir(mem, "internal/db") // always sorted by name
	for _, e := range entries {
		fmt.Printf("  entry %-12s dir=%v\n", e.Name(), e.IsDir())
	}
	info, _ := fs.Stat(mem, "internal")
	fmt.Printf("Stat internal -> dir=%v (synthesized parent)\n", info.IsDir())

	section("2. Errors: ErrNotExist and ErrInvalid")
	_, err = fs.ReadFile(mem, "missing.txt")
	var pe *fs.PathError
	fmt.Printf("missing.txt: IsNotExist=%v asPathError=%v\n",
		errors.Is(err, fs.ErrNotExist), errors.As(err, &pe))
	for _, p := range []string{".", "a/b", "/etc/passwd", "../up", "a/./b", "a//b", "a/", `a\b`, "C:/x"} {
		fmt.Printf("  ValidPath(%-13q) = %v\n", p, fs.ValidPath(p))
	}
	// Which sentinel an invalid name produces depends on the implementation.
	_, err = mem.Open("/go.mod")
	fmt.Printf("MapFS Open(\"/go.mod\"): IsInvalid=%v IsNotExist=%v\n",
		errors.Is(err, fs.ErrInvalid), errors.Is(err, fs.ErrNotExist))

	section("3. WalkDir with SkipDir (lexical order)")
	_ = fs.WalkDir(mem, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "vendor" {
			fmt.Println("  skip", p)
			return fs.SkipDir
		}
		if !d.IsDir() && path.Ext(p) == ".go" {
			fmt.Println("  go file", p)
		}
		return nil
	})

	section("4. Glob and Sub")
	matches, _ := fs.Glob(mem, "internal/*/*.go")
	fmt.Println("Glob internal/*/*.go ->", matches)
	matches, _ = fs.Glob(mem, "**/*.go") // ** is NOT recursive: it is just one segment
	fmt.Println("Glob **/*.go         ->", matches)
	matches, _ = fs.Glob(mem, "*/*/*.go")
	fmt.Println("Glob */*/*.go        ->", matches)
	static, _ := fs.Sub(mem, "static")
	names, _ := fs.Glob(static, "*")
	fmt.Println("Sub(static) Glob *   ->", names)

	section("5. Optional interfaces and fallbacks")
	min := &openOnly{fsys: mem}
	_, _ = fs.ReadFile(min, "go.mod")
	_, _ = fs.ReadDir(min, "static")
	fmt.Printf("openOnly: ReadFile+ReadDir caused %d Open calls\n", min.opens)
	_, isReadFileFS := fs.FS(min).(fs.ReadFileFS)
	_, memIsReadFileFS := fs.FS(mem).(fs.ReadFileFS)
	fmt.Printf("openOnly is ReadFileFS=%v, MapFS is ReadFileFS=%v\n", isReadFileFS, memIsReadFileFS)

	section("6. fstest.TestFS checks an implementation")
	err = fstest.TestFS(min, "go.mod", "static/index.html")
	fmt.Println("TestFS(openOnly) error:", err)
	err = fstest.TestFS(brokenFS{static}, "index.html")
	fmt.Println("TestFS(brokenFS) error:")
	fmt.Println(err)

	section("7. Real disk: os.CopyFS and os.DirFS")
	dir, err := os.MkdirTemp("", "iofs-demo-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	if err := os.CopyFS(dir, static); err != nil { // Go 1.23+
		panic(err)
	}
	disk := os.DirFS(dir)
	b, err := fs.ReadFile(disk, "css/site.css") // forward slash even on Windows
	fmt.Printf("DirFS css/site.css -> %q err=%v\n", b, err)
	osPath := filepath.Join("css", "site.css") // "css\\site.css" on Windows
	fmt.Println("filepath.ToSlash(filepath.Join) =", filepath.ToSlash(osPath))
	fmt.Println("path.Join                       =", path.Join("css", "site.css"))
	_, err = fs.ReadFile(disk, "../outside.txt")
	fmt.Println("DirFS ../outside.txt IsInvalid =", errors.Is(err, fs.ErrInvalid))
}

// openOnly implements only fs.FS (Open). The helpers in io/fs fall back to
// Open + File methods when the optional interfaces are missing.
type openOnly struct {
	fsys  fs.FS
	opens int
}

func (o *openOnly) Open(name string) (fs.File, error) {
	o.opens++
	return o.fsys.Open(name)
}

// brokenFS "helpfully" strips a leading slash instead of rejecting invalid
// names. fs.FS implementations must reject any name where !fs.ValidPath(name).
type brokenFS struct{ fsys fs.FS }

func (b brokenFS) Open(name string) (fs.File, error) {
	return b.fsys.Open(strings.TrimPrefix(name, "/"))
}

func section(title string) { fmt.Printf("\n== %s ==\n", title) }
