# 2026-12-11 · io/fs: the file system interface

## Why learn this
- Code that reads files is easier to test and reuse when it takes an `fs.FS` instead of calling `os.Open` directly. The same function can then read the real disk (`os.DirFS`), files compiled into the binary (`embed.FS`), a zip archive (`*zip.Reader`), or an in-memory tree in tests (`fstest.MapFS`).
- The standard library is built on it: `http.FileServerFS`, `template.ParseFS`, `embed.FS`, `archive/zip`, `os.CopyFS`.
- It is cross-platform by design: `fs.FS` paths always use `/`, even on Windows. Knowing where that boundary is avoids "works on Linux, fails on Windows" bugs.
- It builds on earlier lessons: `io_reader_writer` (an `fs.File` is an `io.Reader`), `error_wrapping` (`*fs.PathError`, `errors.Is`), `interface_values` (type assertions for optional interfaces), and `struct_embedding` (method promotion), and connects to `os_root` and `embed-demo`.

## Core concepts
1. **One required method.** `fs.FS` is `interface{ Open(name string) (fs.File, error) }`. An `fs.File` has `Stat`, `Read` and `Close`. The file system is read-only by design (https://pkg.go.dev/io/fs#FS).
2. **Optional interfaces.** An FS may also implement `ReadFileFS`, `ReadDirFS`, `StatFS`, `SubFS`, `GlobFS` (and `ReadLinkFS` since Go 1.25). The helper functions `fs.ReadFile`, `fs.ReadDir`, `fs.Stat`, `fs.Sub`, `fs.Glob` type-assert for them and fall back to `Open` when they are missing. This is the same "upgrade" pattern as `io.Copy` with `WriterTo`.
3. **Valid paths.** Names are unrooted, slash-separated and clean: `"."`, `"a/b.txt"`. Invalid: `""`, `"/a"`, `"./a"`, `"a/"`, `"a//b"`, `"a/../b"`, `".."`. `fs.ValidPath` only checks this syntax. Backslashes and `C:` are not special to it (https://pkg.go.dev/io/fs#ValidPath).
4. **Errors.** Failures are `*fs.PathError{Op, Path, Err}` wrapping a sentinel: `fs.ErrNotExist`, `fs.ErrInvalid`, `fs.ErrPermission`, `fs.ErrExist`. Check with `errors.Is`, not string comparison. `os.ErrNotExist` is the same value as `fs.ErrNotExist`.
5. **Walking.** `fs.WalkDir(fsys, root, fn)` visits entries in lexical order. Return `fs.SkipDir` to skip a directory (or the rest of the current directory when returned for a file), `fs.SkipAll` to stop without an error, any other error to abort (https://pkg.go.dev/io/fs#WalkDir).
6. **Glob and Sub.** `fs.Glob` uses `path.Match` syntax: `*` never crosses `/`, and there is no recursive `**`. `fs.Sub(fsys, "docs")` returns a view rooted at `docs`. `..` cannot escape it because `..` is never a valid name.
7. **Adapters.** `os.DirFS(dir)` exposes a real directory. `os.CopyFS(dir, fsys)` (Go 1.23) copies an FS to disk. `fstest.MapFS` is an in-memory FS (it creates parent directories for you). `fstest.TestFS` checks that an FS implementation is consistent (https://pkg.go.dev/testing/fstest).

### How it works (standard library)
Based on the go1.26 source (`src/io/fs/*.go`, `src/os/file.go`, `src/testing/fstest/*.go`); internal details may change.
- `fs.ReadFile`: if `fsys` is a `ReadFileFS`, call its `ReadFile`. Otherwise `Open`, `Stat` to guess the size, allocate `size+1`, and `Read` until `io.EOF`, then `Close`. Part 5 counts the calls to show which path ran.
- `fs.Sub` checks `ValidPath(dir)`, uses the FS's own `Sub` if it is a `SubFS`, and otherwise returns a wrapper that rejects invalid names and prefixes `dir + "/"` before calling the parent.
- `os.DirFS(dir).Open(name)` converts the name with `filepathlite.Localize`. That rejects names that are not `ValidPath`, and on Windows also rejects names with `\` or `:` and reserved names such as `NUL`. Rejected names return `fs.ErrInvalid`. Then it joins `dir` with the OS separator. `DirFS` is not a security sandbox: a symlink inside `dir` can point outside. Use `os.Root` / `os.OpenRoot` for that (see `os_root`).
- `fstest.MapFS` does not validate names: `"/README.md"` is just a missing key, so it returns `fs.ErrNotExist` instead of `fs.ErrInvalid` (Part 3 vs Part 6). Implementations differ in which sentinel they return for bad names, so check for "any error" when validating input, and use `fs.ValidPath` yourself if the difference matters.
- `fstest.TestFS` walks the whole tree, opens every file, compares `ReadDir` results with `Open`+`ReadDir`, checks `Stat`, `Glob`, `Sub`, and verifies that the listed expected files exist. Part 7 shows it catching a file that `Open` serves but the directory listing omits.

## Full example
See `main.go`. Verified with `go run .` (2 runs, identical output), `go vet .`, and `GOOS=windows go vet .` / `GOOS=windows go build` on go1.26.3 linux/amd64. I did not run the binary on real Windows; the output is designed to be identical there (Part 6 only prints whether the backslash path failed, because the sentinel differs by OS). Expected output is in [README.md](README.md).

Parts:
1. `fs.ReadFile`, `fs.ReadDir` (sorted), `fs.Stat` on a synthesized directory, raw `Open` + `Close`.
2. `fs.ValidPath` on valid and invalid names.
3. `*fs.PathError`, `errors.Is(err, fs.ErrNotExist)`, and MapFS not validating names.
4. `fs.WalkDir` with `fs.SkipDir`, `fs.Glob` without `**`, `fs.Sub` and `..`.
5. A wrapper that embeds `fs.FS` loses the `ReadFile` fast path; defining `ReadFile` restores it.
6. The same `countMarkdown(fs.FS)` on `MapFS` and on `os.DirFS` after `os.CopyFS`; `filepath.FromSlash` at the OS boundary.
7. `fstest.TestFS` passing on `MapFS` and failing on an inconsistent FS.

## Common pitfalls
1. **Using OS paths with an `fs.FS`.** `filepath.Join("docs", "a.md")` gives `docs\a.md` on Windows, and `os.DirFS` rejects it (`fs.ErrInvalid`). The same code works on Linux, so the bug only shows up on Windows. Inside `fs.FS` code use `path.Join` (forward slashes) and convert with `filepath.FromSlash` / `filepath.ToSlash` only at the boundary with `os` functions. The same rule applies to `embed.FS`.
2. **Wrappers that hide optional interfaces.** A struct that embeds `fs.FS` only promotes `Open`. `fs.ReadFile`, `fs.ReadDir` and `fs.Stat` then take the slower generic path, and `fs.Glob`/`fs.Sub` lose any custom behavior. If you wrap an FS (logging, caching, metrics), forward the optional methods you care about, and run `fstest.TestFS` on the wrapper.
3. **Treating `os.DirFS` as a sandbox, or forgetting `Close`.** `os.DirFS` blocks `..` but follows symlinks out of the directory. For untrusted paths use `os.Root` (lesson `os_root`). And every `fsys.Open` returns an `fs.File` you must `Close`; prefer `fs.ReadFile` / `fs.ReadDir` when you just need the content.

## Exercise (no answer given)
Write `func DirSize(fsys fs.FS, root string) (files int, bytes int64, err error)` and a small `du`-like CLI around it:
- Use `fs.WalkDir`, skip directories whose name starts with `.`, and sum `info.Size()` from `d.Info()`.
- Test it without touching the disk: build a `fstest.MapFS` with known sizes and compare the results. Add a test for an invalid `root` (`"/x"`, `"a/../b"`) and decide which error your function should return.
- Run the CLI on a real directory with `os.DirFS(os.Args[1])`. Try it on Windows with a path like `C:\Users\you\go` and explain why `os.DirFS` takes the OS path but every name inside the walk uses `/`.
- Write a `loggingFS` wrapper that prints each `Open`. Run `fstest.TestFS` on it. Then add `ReadDir` and `Stat` methods and compare how many `Open` calls `DirSize` makes before and after.

## Suggested directory
`io_fs`
