# io/fs: One File System Interface for Disk, Embed and Memory

> Go version used: `go1.26.3`. The example needs Go 1.23+ (`os.CopyFS`); everything else exists since Go 1.16.

## Why learn this

Since Go 1.16, the standard library has a common interface for read-only file trees: `io/fs`.
Code written against `fs.FS` works unchanged with:

- `os.DirFS("dir")` - a real directory on disk
- `embed.FS` - files compiled into the binary (see `embed-demo`)
- `fstest.MapFS` - an in-memory tree, perfect for unit tests
- `(*os.Root).FS()` - traversal-resistant disk access (see `os_root`)
- `zip.Reader`, and your own types

Real uses: `http.FileServerFS`, `template.ParseFS`, migration runners loading SQL from an embedded directory, config loaders, and tests that should not touch the disk.

Docs: https://pkg.go.dev/io/fs · https://pkg.go.dev/testing/fstest · Design: https://go.dev/design/draft-iofs

## Core concepts

### 1. One required method, many optional ones

```go
type FS interface {
    Open(name string) (File, error)
}
```

`fs.File` only needs `Stat`, `Read` and `Close`. Extra capabilities are **optional interfaces**: `ReadFileFS`, `ReadDirFS`, `StatFS`, `GlobFS`, `SubFS` (and `ReadLinkFS` since Go 1.25).

The package-level helpers do a type assertion first and fall back to `Open` otherwise. `fs.ReadDir`, for example (from `$GOROOT/src/io/fs/readdir.go`):

1. if `fsys` is a `ReadDirFS`, call `fsys.ReadDir(name)`;
2. otherwise `Open(name)`, assert the file to `ReadDirFile`, call `ReadDir(-1)` and **sort by name**.

So a type that implements only `Open` still gets every helper; the optional methods are just faster paths. This is the same pattern as `io.Copy` preferring `WriterTo` (see `io_reader_writer`).

### 2. Names are slash-separated, unrooted and clean - on every OS

`fs.ValidPath(name)` must be true: no leading `/`, no trailing `/`, no empty, `.` or `..` elements; `"."` is the root.
Backslash and colon are *valid characters* (`ValidPath("a\\b") == true`), but an implementation must never treat them as separators.
`os.DirFS` runs names through `filepathlite.Localize`, which on Windows rejects `\`, `:` and reserved names such as `NUL`, returning `ErrInvalid`.

Consequence: build `fs.FS` names with the `path` package. `filepath.Join` gives `css\site.css` on Windows; convert with `filepath.ToSlash` if you start from an OS path.

### 3. Errors

- Missing file: a `*fs.PathError` wrapping `fs.ErrNotExist` (`errors.Is` works; `os.ErrNotExist` is the same value).
- Invalid name: the docs only require an error. `os.DirFS` returns `ErrInvalid`, while `fstest.MapFS` returns `ErrNotExist`. Do not depend on which one.

### 4. Walking and matching

- `fs.WalkDir` visits entries in lexical order. Returning `fs.SkipDir` from a directory skips it; returning `fs.SkipAll` stops the walk.
- `fs.Glob` uses `path.Match` syntax per segment. **There is no recursive `**`**: `**` is just `*` matching one segment.
- `fs.Sub(fsys, "static")` returns a view rooted at a subdirectory - useful to strip the prefix of an `embed.FS` before serving it.

### 5. Testing tools

- `fstest.MapFS` is a `map[string]*MapFile`. Parent directories are synthesized, so you only list files.
- `fstest.TestFS(fsys, expected...)` opens, reads, stats and walks the whole tree and checks that the implementation follows the contract (including rejecting invalid names).
- `os.CopyFS(dir, fsys)` (Go 1.23) writes an `fs.FS` to disk; it fails if a destination file already exists.

## Example

`main.go` (run with `go run .`). Output is deterministic. It was run on Linux with go1.26.3 and cross-compiled with `GOOS=windows`; every line is expected to be the same on Windows, but it was not executed there.

Expected output:

```text
== 1. ReadFile / ReadDir / Stat ==
ReadFile static/index.html -> "<h1>hi</h1>\n" err=<nil>
  entry db.go        dir=false
  entry db_test.go   dir=false
Stat internal -> dir=true (synthesized parent)

== 2. Errors: ErrNotExist and ErrInvalid ==
missing.txt: IsNotExist=true asPathError=true
  ValidPath("."          ) = true
  ValidPath("a/b"        ) = true
  ValidPath("/etc/passwd") = false
  ValidPath("../up"      ) = false
  ValidPath("a/./b"      ) = false
  ValidPath("a//b"       ) = false
  ValidPath("a/"         ) = false
  ValidPath("a\\b"       ) = true
  ValidPath("C:/x"       ) = true
MapFS Open("/go.mod"): IsInvalid=false IsNotExist=true

== 3. WalkDir with SkipDir (lexical order) ==
  go file cmd/app/main.go
  go file internal/db/db.go
  go file internal/db/db_test.go
  skip vendor

== 4. Glob and Sub ==
Glob internal/*/*.go -> [internal/db/db.go internal/db/db_test.go]
Glob **/*.go         -> []
Glob */*/*.go        -> [cmd/app/main.go internal/db/db.go internal/db/db_test.go vendor/x/x.go]
Sub(static) Glob *   -> [css index.html]

== 5. Optional interfaces and fallbacks ==
openOnly: ReadFile+ReadDir caused 2 Open calls
openOnly is ReadFileFS=false, MapFS is ReadFileFS=true

== 6. fstest.TestFS checks an implementation ==
TestFS(openOnly) error: <nil>
TestFS(brokenFS) error:
TestFS found errors:
css: Open(/css) succeeded, want error
css/site.css: Open(/css/site.css) succeeded, want error
index.html: Open(/index.html) succeeded, want error
.: Open(/.) succeeded, want error

== 7. Real disk: os.CopyFS and os.DirFS ==
DirFS css/site.css -> "body{}\n" err=<nil>
filepath.ToSlash(filepath.Join) = css/site.css
path.Join                       = css/site.css
DirFS ../outside.txt IsInvalid = true
```

What to notice:

- Section 2: `a\b` and `C:/x` are valid `fs` names, and `MapFS` reports an invalid name as "not exist".
- Section 3: `vendor` is skipped, so `vendor/x/x.go` is never visited.
- Section 4: `**/*.go` finds nothing; there are no `.go` files exactly two levels deep.
- Section 5: `openOnly` has only `Open`, yet `ReadFile` and `ReadDir` work through the fallback (one `Open` each).
- Section 6: `brokenFS` strips a leading `/` "to be nice", and `TestFS` reports every such name.

## Common pitfalls

1. **Using `filepath` for `fs.FS` names.** On Windows `filepath.Join("css", "site.css")` is `css\site.css`, which `os.DirFS` rejects and `embed.FS`/`MapFS` simply cannot find. Use `path.Join`, or `filepath.ToSlash` on OS paths.
2. **Passing a rooted or dirty name.** `fsys.Open("/static/index.html")` or `"./static"` fails. Strip the prefix yourself (`strings.TrimPrefix(r.URL.Path, "/")`, then `path.Clean`) and check `fs.ValidPath`.
3. **Expecting `**` in `fs.Glob`.** It is not recursive. Use `fs.WalkDir` plus `path.Match` on each name for deep matching.

Bonus: `os.DirFS` is **not** a sandbox against symlinks - a symlink inside the directory can point outside it. Use `(*os.Root).FS()` for that (see `os_root`).

## Exercise

Write `func FindLarge(fsys fs.FS, root string, minBytes int64, skip []string) ([]string, error)` that:

- walks `root` with `fs.WalkDir` and returns the paths of regular files whose size is at least `minBytes`, sorted by size descending (ties by path);
- skips any directory whose name is in `skip` (e.g. `.git`, `node_modules`);
- returns an error wrapping `fs.ErrInvalid` if `root` is not a valid path.

Test it with a `fstest.MapFS` (use `MapFile.Data` of different lengths), then call it with `os.DirFS(".")` on this repository.
Bonus: wrap your test FS in a type that implements only `Open` and confirm the result is the same.
