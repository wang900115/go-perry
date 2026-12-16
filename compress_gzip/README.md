# compress_gzip

Streaming compression with `compress/gzip` (RFC 1952).

- `gzip.Writer` is an `io.WriteCloser`: only `Close` writes the final block and the CRC-32/size trailer; `Flush` does not.
- Header fields (`Name`, `Comment`, `ModTime` in whole seconds) must be set before the first `Write`.
- Corruption (`gzip.ErrChecksum`) is reported only at EOF, after the data was already returned; not-gzip input is `gzip.ErrHeader`.
- Readers are multistream by default; `Multistream(false)` + `Reset` iterates members.
- Levels: `NoCompression`, `HuffmanOnly`, `BestSpeed` ... `BestCompression`; invalid levels return an error.
- Stream through `io.Pipe` and cap output with `io.LimitReader` against decompression bombs.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
