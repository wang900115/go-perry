# io_fs

The read-only file system abstraction `io/fs` and its test helpers.

- `fs.FS` has one method, `Open(name)`; extra abilities (`ReadFileFS`, `StatFS`, `ReadDirFS`, `GlobFS`, `SubFS`, `ReadLinkFS`) are optional interfaces that helpers like `fs.ReadFile` check first.
- fs paths are always slash-separated, unrooted and clean (`fs.ValidPath`), even on Windows.
- `fstest.MapFS` is an in-memory FS for tests; note it returns `ErrNotExist`, not `ErrInvalid`, for invalid names.
- `fs.WalkDir` (lexical order, `fs.SkipDir`), `fs.Glob` (per-element patterns), `fs.Sub` (re-rooting).
- The same function runs on `MapFS`, `os.DirFS`, `embed.FS`; Go 1.23 `os.CopyFS` writes an FS to disk.
- `fstest.TestFS` checks that a custom implementation behaves correctly.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
