# compress/gzip: streaming compression, trailers and integrity

## Why learn this

gzip is everywhere: `Content-Encoding: gzip` in HTTP, `.tar.gz` and `.log.gz` files, compressed backups and exports, payloads stored in object storage or queues. `compress/gzip` gives you a streaming `io.Writer`/`io.Reader` pair, so it composes with everything from the `io_reader_writer` and `bufio_scanner` topics. The API is small, but a few mistakes (forgetting `Close`, trusting data before EOF, unbounded decompression) produce truncated files or security bugs.

## Core concepts

### The format (RFC 1952)

A gzip member is:

```
10-byte header (1f 8b 08 flags mtime xfl os) [optional name/comment/extra]
DEFLATE-compressed data (compress/flate)
8-byte trailer: CRC-32 of the uncompressed data + uncompressed size mod 2^32
```

`gzip.Writer` wraps a `flate.Writer` and updates a CRC-32 as you write. The header is written lazily on the first `Write` (or on `Close`), which is why header fields must be set before that.

### Writer: `Close` is not optional

- `Write` buffers inside the DEFLATE compressor; output appears in chunks.
- `Flush` emits a sync block so a reader can decode everything written so far (useful for network protocols), but the stream is still incomplete.
- `Close` emits the final block and the trailer. It does **not** close the underlying writer. Always check its error.
- `NewWriterLevel` accepts `HuffmanOnly` (-2), `DefaultCompression` (-1), `NoCompression` (0) and 1..9; anything else returns an error. `Reset(w)` reuses a writer (and its large internal state) for a new stream.

### Reader: integrity is checked at EOF

`gzip.NewReader` reads and validates the header immediately (`gzip.ErrHeader` for non-gzip input). `Read` returns decompressed data as it goes and only compares the CRC-32 and size when it reaches the trailer. So a corrupted stream can hand you all of its bytes **before** returning `gzip.ErrChecksum`. A stream cut short returns `io.ErrUnexpectedEOF`.

### Multistream

Concatenating gzip files produces a valid gzip file. By default the Reader decodes all members back to back as one stream. `Multistream(false)` makes it stop at the end of each member; `Reset(r)` then starts the next one (the source must implement `io.ByteReader` so no bytes are over-read), and returns `io.EOF` when there are no more.

### Decompression bombs

Highly repetitive input compresses enormously (10 MiB of zeros becomes about 10 KB). Never `io.ReadAll` untrusted gzip without a limit: wrap the reader in `io.LimitReader(zr, max+1)` and reject if you get more than `max` bytes. On the HTTP side, `http.MaxBytesReader` limits the compressed body, not the decompressed size.

## Run

```bash
go run .
```

Expected output (compressed sizes come from the Go 1.26.3 DEFLATE implementation and may differ in other Go versions; everything else is stable):

```
== 1. Round trip ==
  original 8800 bytes -> compressed 106 bytes
  magic bytes: 1f 8b 08 (1f 8b = gzip, 08 = deflate)
  round trip equal: true err: <nil>

== 2. Forgetting Close truncates the stream ==
  Flush without Close: unexpected EOF
  is io.ErrUnexpectedEOF: true

== 3. Header metadata (set before the first Write) ==
  Name="report.txt" Comment="daily export"
  ModTime (UTC): 2026-12-16T09:30:15Z (sub-second part dropped)
  body="hello\n"

== 4. Corruption is reported only at EOF ==
  bytes already returned: 8800
  error at EOF: gzip: invalid checksum
  is gzip.ErrChecksum: true
  not gzip: gzip: invalid header | is gzip.ErrHeader: true

== 5. Multistream: concatenated members ==
  default reader: "part one\npart two\n"
  member 1: "part one\n"
  member 2: "part two\n"

== 6. Compression levels ==
  NoCompression      ( 0):  8828 bytes
  HuffmanOnly        (-2):  5045 bytes
  BestSpeed          ( 1):   148 bytes
  DefaultCompression (-1):   106 bytes
  BestCompression    ( 9):   106 bytes
  level 42: gzip: invalid compression level: 42

== 7. Streaming with io.Pipe (no full copy in memory) ==
  decompressed bytes: 10000 err: <nil>

== 8. Capping output against decompression bombs ==
  10 MiB of zeros compresses to 10224 bytes
  rejected: output exceeds 1048576 bytes
```

## Common pitfalls

1. **Not calling (or not checking) `Close`.** `defer zw.Close()` with the error ignored, or returning the buffer before `Close`, gives a file without a trailer: readers fail with `unexpected EOF`. Close the gzip writer first, then the file or pipe underneath it.
2. **Acting on data before EOF.** The checksum is verified only at the end. If you stream rows into a database while decompressing, a corrupted file is detected after the rows are already in. Read to EOF and check the error (or stage the output) before committing.
3. **Unbounded decompression of untrusted input.** Limit the decompressed size with `io.LimitReader`/`io.CopyN`; limiting the compressed size alone does not protect you.

## Exercise

Write a small CLI `gzcat` that takes file paths as arguments. For each file: if it starts with the gzip magic bytes, decompress it (supporting multistream files and printing each member's `Name` header to stderr when present); otherwise copy it unchanged. Refuse any file whose decompressed size exceeds a `-max` flag (default 100 MiB) and exit with a non-zero code on checksum errors. Test it with a file made by `cat a.gz b.gz > ab.gz` and with a deliberately truncated `.gz` file.

## References

- https://pkg.go.dev/compress/gzip
- https://pkg.go.dev/compress/flate
- https://pkg.go.dev/io#LimitReader
- https://www.rfc-editor.org/rfc/rfc1952
