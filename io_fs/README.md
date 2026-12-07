# io_fs

The `io/fs` abstraction: one read-only, slash-separated file system interface implemented by `os.DirFS`, `embed.FS`, `fstest.MapFS`, `os.Root.FS` and your own types.

- `fs.FS` has a single method, `Open`; `fs.ReadFile`, `fs.ReadDir`, `fs.Stat`, `fs.Glob`, `fs.Sub` use optional interfaces (`ReadFileFS`, `ReadDirFS`, ...) when present and fall back to `Open` otherwise.
- Names are always `/`-separated, unrooted and clean (`fs.ValidPath`), even on Windows: use `path`, not `path/filepath`, to build them.
- Missing files match `fs.ErrNotExist`; which sentinel an invalid name gives depends on the implementation (`MapFS` -> `ErrNotExist`, `os.DirFS` -> `ErrInvalid`).
- `fs.WalkDir` visits in lexical order and honors `fs.SkipDir`; `fs.Glob` has no recursive `**`.
- `fstest.MapFS` for in-memory tests, `fstest.TestFS` to verify an implementation, `os.CopyFS` (Go 1.23) to materialize an `fs.FS` on disk.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
