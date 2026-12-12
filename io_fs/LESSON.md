# io/fs: Writing Code Against a File System Interface

> Go version used: `go1.26.3`. The example needs Go 1.23+ (`os.CopyFS`). `io/fs`, `os.DirFS` and `testing/fstest` exist since Go 1.16.

## Why learn this

Code that calls `os.Open` directly is tied to the real disk: tests need temp directories, and the same logic cannot read from an embedded bundle or a zip file. `io/fs` defines a small read-only interface that many sources implement:

- `os.DirFS(dir)` and `(*os.Root).FS()`: a directory on disk
- `embed.FS`: files compiled into the binary (see `embed-demo`)
- `*zip.Reader`: the contents of a zip archive
- `fstest.MapFS`: a map in memory, ideal for unit tests
- `http.FS` / `http.FileServerFS`: serve any `fs.FS` over HTTP; `template.ParseFS`: load templates from any `fs.FS`

Write your function to take an `fs.FS` and it works with all of them.

Docs: https://pkg.go.dev/io/fs · https://pkg.go.dev/testing/fstest · https://pkg.go.dev/os#DirFS · https://pkg.go.dev/os#CopyFS

## Core concepts

### 1. One required method, many optional ones

```go
type FS interface {
    Open(name string) (File, error)
}
```

Everything else is an **optional interface**: `ReadFileFS`, `ReadDirFS`, `StatFS`, `GlobFS`, `SubFS`, and `ReadLinkFS` (Go 1.25). Package-level helpers (`fs.ReadFile`, `fs.ReadDir`, `fs.Stat`, `fs.Glob`, `fs.Sub`) first do a type assertion for the faster method and otherwise fall back to `Open` + read. This is the same "upgrade via type assertion" trick as `io.Copy` checking for `WriterTo` (see `io_reader_writer`).

Consequence: **a wrapper type that only implements `Open` hides the wrapped value's fast paths.**

### 2. fs paths are not OS paths

`fs.ValidPath` defines a valid name:

- slash-separated (`/`), on every OS, including Windows
- unrooted: no leading `/`
- no `.` or `..` elements, no empty elements, no trailing `/`
- the root itself is `"."`

Use the `path` package (not `path/filepath`) to join and match fs names. A backslash is just an ordinary character for `ValidPath`; `os.DirFS` converts the name with the same logic as `filepath.Localize` (Go 1.23), which on Windows rejects names containing `\` or `:` and reserved names such as `NUL` (see `dirFS.join` in `$GOROOT/src/os/file.go` and https://pkg.go.dev/path/filepath#Localize).

Implementations *should* reject invalid names with a `*fs.PathError` wrapping `fs.ErrInvalid`, but not all do: **`fstest.MapFS` simply reports `fs.ErrNotExist`**.

### 3. Walking, globbing, re-rooting

- `fs.WalkDir(fsys, ".", fn)` visits entries in lexical order; return `fs.SkipDir` to prune a directory, `fs.SkipAll` to stop.
- `fs.Glob` uses `path.Match` syntax per element: `*` never crosses `/`, and there is no `**`.
- `fs.Sub(fsys, "dir")` returns an FS rooted at `dir`; `..` cannot escape it because `..` is never a valid name.

### 4. How `fstest.MapFS` works

`MapFS` is `map[string]*MapFile`. Parent directories are synthesized from the keys, so you only list files. Opening or listing a directory iterates the whole map, so keep it to a few hundred entries, and do not modify the map while it is being read concurrently.

### 5. `os.DirFS` is not a sandbox

`os.DirFS("/prefix").Open("f")` is just `os.Open("/prefix/f")`: a symlink inside the tree can point outside it, and a relative `dir` follows later `Chdir` calls. Use `os.Root` / `Root.FS()` (see `os_root`) when the tree contains untrusted content.

### 6. `fstest.TestFS`

`fstest.TestFS(fsys, expected...)` opens, reads, seeks, stats and lists everything, and checks that all the optional methods agree with `Open`. Run it in tests of any custom `fs.FS`.

## Example

`main.go` (run with `go run .`). The output is deterministic and is the same on Linux and Windows.

Expected output:

```text
== 1. fs.ValidPath rules ==
"."              valid=true
"go.mod"         valid=true
"cmd/app"        valid=true
"/go.mod"        valid=false
"./go.mod"       valid=false
"cmd/../go.mod"  valid=false
"cmd/"           valid=false
"cmd\\app"       valid=true
MapFS Open("/go.mod"): ErrInvalid: false | ErrNotExist: true
Open("nope.txt"): ErrNotExist: true | PathError.Op: true

== 2. fs.WalkDir (skip testdata) ==
dir  .
file README.md
dir  cmd
dir  cmd/app
file cmd/app/main.go
file go.mod
dir  internal
dir  internal/db
file internal/db/db.go
file internal/db/db_test.go
err: <nil>

== 3. fs.Glob and fs.Sub ==
Glob("*.go"): []
Glob("*/*/*.go"): [cmd/app/main.go internal/db/db.go internal/db/db_test.go]
Glob("["): syntax error in pattern
Sub("internal") + Glob("db/*_test.go"): [db/db_test.go]
ReadFile(sub, "../go.mod") ErrInvalid: true

== 4. Optional interfaces ==
Open-only wrapper: "module demo\n" opens=1
with ReadFile:     "module demo\n" opens=0 reads=1
wrapper is StatFS: false | MapFS is StatFS: true

== 5. Same code: MapFS vs os.DirFS ==
MapFS:
  cmd/app/main.go          3
  internal/db/db.go        1
  internal/db/db_test.go   3
os.DirFS (after os.CopyFS):
  cmd/app/main.go          3
  internal/db/db.go        1
  internal/db/db_test.go   3
Stat("cmd/app/main.go") err: <nil>
DirFS Open("/go.mod"): ErrInvalid: true

== 6. fstest.TestFS ==
countingFS: <nil>
expect missing.go: expected but not found: missing.go
```

What to notice:

- Section 1: `"cmd/"`, `"./go.mod"` and `"/go.mod"` are all invalid, and `MapFS` reports the invalid name as "does not exist".
- Section 3: `Glob("*.go")` finds nothing at the root because `*` does not cross `/`.
- Section 4: the Open-only wrapper forces `fs.ReadFile` to use `Open`; adding a `ReadFile` method makes it skip `Open` entirely. The wrapper is also no longer a `StatFS`.
- Section 5: `lineCounts` is written once and runs on memory and disk; `os.DirFS` does return `ErrInvalid`.

## Common pitfalls

1. **Using `filepath.Join` to build fs names.** On Windows it produces `cmd\app\main.go`, which `os.DirFS` rejects and `MapFS` cannot find. Use `path.Join` or plain `/`.
2. **Wrappers that hide optional interfaces.** A logging/metrics wrapper with only `Open` makes `fs.ReadFile`, `fs.Stat` and `fs.ReadDir` slower (and loses `ReadLinkFS`). Implement the optional methods you need and forward them.
3. **Treating `os.DirFS` as a security boundary**, or forgetting to `Close` the `fs.File` returned by `Open` inside a `WalkDir` callback (file handles leak; on Windows an open file also blocks deleting it).

## Exercise

Write `func Largest(fsys fs.FS, n int) ([]string, error)` that returns the `n` largest regular files (by size, ties broken by name) anywhere in `fsys`, skipping any directory named `testdata` or starting with `.`.

- Test it with `fstest.MapFS` only (no temp directories), including an empty FS and `n` larger than the number of files.
- Then build a `limitFS` wrapper that returns an error wrapping `fs.ErrPermission` when a file is larger than a limit, and check that `fstest.TestFS` still passes for the files under the limit.
- Bonus: make `limitFS` implement `fs.StatFS` so `Largest` does not need to `Open` each file.
