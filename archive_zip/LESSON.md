# archive/zip: central directory, random access and zip slip

## Why learn this

ZIP is the container format behind `.zip` downloads, `.jar`/`.apk`/`.docx`/`.xlsx` files, Windows "Send to compressed folder", AWS Lambda deployment packages and many "export all as zip" buttons. In Go you meet it when you build an export endpoint, unpack user uploads, read Office files, or bundle static assets. It builds directly on the `compress_gzip`, `io_reader_writer` and `io_fs` topics, and its main security bug (zip slip) is the same problem `os_root` solves.

## Core concepts

### The layout (PKWARE APPNOTE)

```
[local file header "PK\x03\x04" + name][file data]   <- entry 1
[local file header][file data]                        <- entry 2
...
[central directory: one "PK\x01\x02" record per entry, with offsets]
[end of central directory "PK\x05\x06" + comment]
```

Unlike gzip (one stream), a zip is a set of independently compressed entries plus an index at the **end**. That one design decision explains most of the API:

- **Writing** is streaming: `zip.NewWriter(w)` writes each entry as you go. Only `Close` writes the central directory and end record. `Flush` just pushes buffered bytes to the underlying writer. `Close` does not close the underlying writer.
- **Reading** starts from the end: `zip.NewReader(r io.ReaderAt, size int64)` (or `zip.OpenReader(path)`) seeks to the end record, then reads the central directory. That is why it needs random access and the total size, and why you cannot read a zip from a plain `io.Reader` such as an HTTP body without buffering it (to memory or a temp file) first.
- Each entry can be opened on its own (`f.Open()`), so listing or extracting one file from a 2 GB archive is cheap.

### Writing entries

- `zw.Create(name)` is shorthand for `CreateHeader(&FileHeader{Name: name, Method: Deflate})`.
- `CreateHeader` lets you set `Method` (`zip.Store` = no compression, `zip.Deflate`), `Modified`, `Comment`, permissions via `SetMode`.
- The `io.Writer` returned for an entry is valid only until the next `Create`/`CreateHeader`/`Close` call.
- A name ending in `/` is a directory entry. Names must use `/`, never `\`.
- `Writer.AddFS(fsys)` (Go 1.22) walks an `fs.FS` and adds every file (current versions also add directory entries, as section 7 of the output shows). `Writer.Copy(f)` copies an entry from another archive without recompressing.

### Reading entries

- `zr.File` is the list from the central directory: `Name`, `Method`, `CompressedSize64`, `UncompressedSize64`, `Modified`, `CRC32`, `FileInfo()`.
- `f.Open()` returns an `io.ReadCloser` that decompresses and computes CRC-32 as you read. Like gzip, the checksum is compared only at EOF: a corrupted entry returns all its (wrong) bytes and then `zip.ErrChecksum`.
- `*zip.Reader` implements `fs.FS` (Go 1.16), so `fs.ReadFile`, `fs.WalkDir`, `fs.Glob`, `http.FS` and `template.ParseFS` work on an archive. Directories are synthesized from the file names.

### Zip slip

Entry names are just bytes chosen by whoever made the archive. `../../evil.txt`, `/etc/cron.d/job` or `..\windows\x.txt` (a parent path on Windows) joined naively with `filepath.Join(dest, f.Name)` writes outside the destination. Since Go 1.20, `NewReader`/`OpenReader` can detect this, but only if you opt in with `GODEBUG=zipinsecurepath=0`; then they return `zip.ErrInsecurePath` **together with a usable reader**. By default nothing is rejected, so validate each name yourself: replace `\` with `/`, then require `filepath.IsLocal`, or extract through an `os.Root` (Go 1.24), which also blocks symlink escapes.

### Declared sizes can lie

`UncompressedSize64` comes from the archive itself. Use it for a quick reject, but always cap the bytes you actually read (`io.LimitReader(rc, max+1)`), the same defense as for gzip decompression bombs.

## Run

```bash
go run .
```

Expected output (compressed sizes come from the Go 1.26.3 DEFLATE implementation and may differ in other Go versions; everything else is stable, including on Windows):

```
== 1. Writing: entries, methods, Close writes the central directory ==
  bytes before Close: 243, after Close: 480 (central directory + end record)
  starts with local header PK\x03\x04: true
  end-of-central-directory record at offset 441 of 480

== 2. Forgetting Close: no central directory, not a zip ==
  NewReader: zip: not a valid zip file | is zip.ErrFormat: true

== 3. Reading: io.ReaderAt + size, the central directory is at the end ==
  comment: "built by go-perry", entries: 3
  docs/readme.txt  Deflate size=2800 compressed=  57 dir=false mod=2026-12-17 20:00:00
  data/raw.bin     Store   size=   4 compressed=   4 dir=false mod=2026-12-17 20:00:00
  empty/           Store   size=   0 compressed=   0 dir=true  mod=2026-12-17 20:00:00
  data/raw.bin = de ad be ef err=<nil>

== 4. CRC-32 is checked at EOF of each entry ==
  data returned anyway: "important numbers: 92"
  err: zip: checksum error | is zip.ErrChecksum: true

== 5. Zip slip: entry names are untrusted paths ==
  default NewReader err: <nil>
  zipinsecurepath=0: err=zip: insecure file path | is ErrInsecurePath: true | reader usable: true
  extract "ok/fine.txt"     -> out/ok/fine.txt
  REJECT "../../evil.txt"   (not a local path)
  REJECT "/etc/cron.d/job"  (not a local path)
  REJECT "..\\windows\\x.txt" (not a local path)

== 6. *zip.Reader is an fs.FS ==
  dir  .
  dir  data
  file data/raw.bin
  dir  docs
  file docs/readme.txt
  dir  empty
  fs.ReadFile docs/readme.txt: 2800 bytes, err=<nil>
  missing: is fs.ErrNotExist: true

== 7. Writer.AddFS (Go 1.22): zip a whole fs.FS ==
  site/
  site/css/
  site/css/style.css
  site/img/
  site/img/logo.svg
  site/index.html

== 8. Declared sizes are metadata: cap what you actually read ==
  archive 10356 bytes, declares 10485760 uncompressed bytes
  quick reject by header: 10485760 > 1048576
  rejected while reading: more than 1048576 bytes
```

## Common pitfalls

1. **Not calling (or not checking) `Close`.** Without it there is no central directory and readers report `zip: not a valid zip file` (`zip.ErrFormat`), even though all the entry data is there. With a file, close the zip writer first, check its error, then close the file. Also do not keep writing to an entry's writer after calling `Create` for the next entry.
2. **Extracting with `filepath.Join(dest, f.Name)` without validation (zip slip).** The default `archive/zip` behavior does not reject `../` or absolute names. Check every name (`filepath.IsLocal` after normalizing `\`), or use `os.Root`. Also skip or handle symlink entries (`f.Mode()&fs.ModeSymlink`) deliberately.
3. **Trusting the archive's metadata.** `UncompressedSize64` can be wrong and the CRC is only checked at EOF. Cap the bytes you read and treat an entry as valid only after reading it to the end without error.

## Exercise

Write a CLI `unzipsafe -max 100MiB archive.zip destdir` that extracts an archive:

- reject (and report) every entry whose name is not local, and every symlink entry;
- create directories as needed and preserve `Modified` times with `os.Chtimes`;
- stop with a non-zero exit code if the total decompressed bytes exceed `-max`, or if any entry fails its CRC check (and delete the partially written file);
- bonus: implement the extraction with `os.OpenRoot(destdir)` and compare it with your `filepath.IsLocal` version.

Test it with a normal zip, a zip built in Go with a `../x` entry, and a zip with one byte flipped.

## References

- https://pkg.go.dev/archive/zip
- https://pkg.go.dev/archive/zip#NewReader (ErrInsecurePath and `zipinsecurepath`)
- https://go.dev/doc/godebug (GODEBUG settings)
- https://pkg.go.dev/path/filepath#IsLocal
- https://pkg.go.dev/os#Root
- https://go.dev/doc/go1.20#archive/zip
- https://pkware.cachefly.net/webdocs/casestudies/APPNOTE.TXT (ZIP format specification)
