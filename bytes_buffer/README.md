# bytes_buffer

`bytes.Buffer` in depth: how it stores data, grows, and gets reused.

- The zero value is ready to use; unread data is `buf[off:len(buf)]` (`Len`), `Cap` is the whole array.
- `Bytes()`, `Next(n)` and `AvailableBuffer()` alias the internal array and go stale after the next modification; `String()` copies.
- Growth: a 64-byte first allocation for small writes, sliding unread data down when it fits in half the array, otherwise a new array of at least twice the capacity. `Grow(n)` preallocates.
- `Reset` and `Truncate` keep the array for reuse.
- `WriteTo`/`ReadFrom` are the `io.Copy` fast paths.
- `UnreadRune` works only right after `ReadRune`; `UnreadByte` after any successful read; a write invalidates both.
- Never copy a non-empty Buffer by value: the copies share one array.
- Go 1.21 `AvailableBuffer` + `strconv.AppendInt` appends with zero allocations.
- Buffer vs `strings.Builder` vs `bytes.Reader`, and `sync.Pool` reuse that drops oversized buffers.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
