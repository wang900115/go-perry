# io_fs

Read-only file trees with `io/fs`.

- `fs.FS` has one method, `Open`; names are slash-separated, unrooted, without `.`/`..` (`fs.ValidPath`), even on Windows.
- Helpers (`fs.ReadFile`, `ReadDir`, `Stat`, `Glob`, `Sub`) use optional interfaces when present and fall back to `Open`.
- `fs.WalkDir` walks in lexical order; `fs.SkipDir` skips a directory, `fs.SkipAll` stops; a missing root reaches the callback with `d == nil`.
- `fs.Glob` has no `**`; `fs.Sub` re-roots and cannot be escaped with `..`.
- `fstest.MapFS` for in-memory tests and `fstest.TestFS` to validate an implementation.
- `os.DirFS` rejects invalid names with `ErrInvalid` (`MapFS` says `ErrNotExist`) and does not block symlink escapes.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
