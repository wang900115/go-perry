# archive_zip

Reading and writing ZIP archives with `archive/zip`.

- Layout: local headers + data first, the central directory and end record last; `Writer.Close` writes them, `Flush` does not.
- `zip.NewReader` needs an `io.ReaderAt` and the total size because it starts from the end; entries are random-access.
- `Store` vs `Deflate`, directory entries ending in `/`, `FileHeader.Modified`, archive comments.
- CRC-32 is verified only at the end of each entry (`zip.ErrChecksum`), after the data was returned.
- Zip slip: entry names are untrusted; validate with `filepath.IsLocal` (or `os.Root`), `GODEBUG=zipinsecurepath=0` and `zip.ErrInsecurePath`.
- `*zip.Reader` implements `fs.FS`; Go 1.22 `Writer.AddFS` zips a whole `fs.FS`.
- Declared sizes are metadata: cap the bytes actually decompressed.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
