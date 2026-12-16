# bytes.Buffer: Storage, Growth, Aliasing and Reuse

> Go version used: `go1.26.3`. Everything in the example works on Go 1.22+ (`AvailableBuffer` was added in Go 1.21, `for range 100` needs Go 1.22). The growth rules below were checked against `$GOROOT/src/bytes/buffer.go` in Go 1.26.

## Why learn this

`bytes.Buffer` is the default in-memory `io.Reader` + `io.Writer` in Go:

- Building request/response bodies, templates, JSON or CSV output before sending it
- Capturing output in tests (`var out bytes.Buffer; cmd.Stdout = &out`)
- Hot paths such as loggers and encoders that reuse buffers to avoid allocations

Most bugs with it are not about the API but about memory: a slice from `Bytes()` that silently changes, a Buffer copied by value, or a pool that keeps megabyte arrays alive.
This lesson builds on `io_reader_writer` (the `io.Copy` fast paths), `slice_internals` (shared backing arrays) and `string_utf8` (`strings.Builder` vs `+=`).

Docs: https://pkg.go.dev/bytes#Buffer

## Core concepts

### 1. The data structure

```go
type Buffer struct {
	buf      []byte // contents are the bytes buf[off : len(buf)]
	off      int    // read at &buf[off], write at &buf[len(buf)]
	lastRead readOp // last read operation, so that Unread* can work correctly.
}
```

- The **zero value is an empty buffer ready to use**; `bytes.NewBuffer(b)` and `NewBufferString(s)` only pre-fill it (and `NewBuffer` takes ownership of `b`).
- **Reads advance `off`, writes append at `len(buf)`.** `Len()` is the unread part (`len(buf) - off`), `Cap()` is `cap(buf)`, `Available()` is `cap(buf) - len(buf)`.
- Read bytes are not freed: they stay in front of `off` until the buffer resets or slides. When a `Read` finds the buffer empty it calls `Reset`, so a fully drained buffer starts writing at index 0 again.

### 2. Aliasing: `Bytes`, `Next`, `AvailableBuffer` vs `String`

- `Bytes()` returns `buf[off:]`, `Next(n)` returns `buf[off:off+n]` and advances, and Go 1.26 adds `Peek(n)` which returns the same view without advancing. **These are views of the internal array**, valid only until the next modification (`Write`, `Read`, `Reset`, `Truncate`, ...). After `Reset` the next write reuses the same bytes, so an old `Next` result changes.
- `String()` returns `string(buf[off:])`, which **copies**. Use `bytes.Clone(b.Bytes())` when you need to keep a `[]byte`.
- `ReadBytes`/`ReadString` also return copies.

### 3. How the buffer grows

Every write first tries to reslice into spare capacity (`tryGrowByReslice`). Only if that fails, `grow(n)` runs:

1. If the buffer is empty but `off != 0`, it resets first.
2. **Bootstrap:** if `buf` is `nil` and `n <= 64` (`smallBufferSize`), it allocates `make([]byte, n, 64)`. That is why the first small write shows `Cap=64`.
3. **Slide down:** if `n <= cap/2 - Len()`, it copies the unread bytes to the front of the **same** array (`copy(b.buf, b.buf[b.off:])`). It only needs `Len()+n <= cap` to slide, but requires the result to fit in half, so it does not spend all its time copying.
4. **Reallocate:** otherwise `growSlice` allocates a new array of at least `2*cap` (or enough for the data if that is more), rounded up to a runtime size class via `append`, and copies only the unread bytes.

`Grow(n)` runs the same logic once so that the next `n` bytes fit without another allocation. Use it when you know the final size, as with `make([]byte, 0, n)` for slices.
If the size cannot be allocated, the buffer panics with `bytes.ErrTooLarge`.

### 4. `Reset` and `Truncate`

- `Reset()` sets `buf = buf[:0]` and `off = 0`: the **array is kept** for the next writes. This is what makes reuse cheap.
- `Truncate(n)` keeps the first `n` **unread** bytes and also keeps the array; `Truncate(0)` is `Reset`. It panics if `n` is negative or larger than `Len()`.

### 5. `WriteTo`, `ReadFrom` and `io.Copy`

`io.Copy(dst, src)` first checks if `src` implements `io.WriterTo`, then if `dst` implements `io.ReaderFrom` (see `copyBuffer` in `$GOROOT/src/io/io.go`).

- `Buffer.WriteTo(w)` hands all unread bytes to `w` in **one** `Write` call, then resets the buffer. No 32 KiB intermediate buffer.
- `Buffer.ReadFrom(r)` repeatedly calls `grow(MinRead)` (`MinRead = 512`) and reads straight into the spare capacity until `io.EOF`, which it turns into a `nil` error. The reader in section 5 is called twice: once for the data and once to get `io.EOF`.

### 6. `UnreadByte` and `UnreadRune`

The `lastRead` field records the last operation:

- `UnreadRune` works only if the last operation was a successful `ReadRune` (it steps back by that rune's size). It is stricter than `UnreadByte`.
- `UnreadByte` works after any read that returned at least one byte (`Read`, `ReadByte`, `ReadRune`, `Next`, `ReadBytes`, ...).
- Any write, `Reset`, `Truncate` or a second `Unread*` sets `lastRead` to invalid, so only **one** step back is possible.

### 7. Do not copy a non-zero Buffer

Assigning `b := a` copies the slice header, so both values point to the same array and overwrite each other's bytes (section 7 prints `"hi??"` twice).
The struct comment in `buffer.go` explains that the `noCopy` trick (used by `sync.Mutex` and `sync.WaitGroup`) is not used because `go vet` cannot tell zero from non-zero buffers, so **vet will not warn you**. Always pass and store `*bytes.Buffer`.

### 8. `AvailableBuffer` (Go 1.21)

`AvailableBuffer()` returns `buf[len(buf):]`: an empty slice whose capacity is the free space. Append to it with `strconv.AppendInt`, `strconv.AppendQuote`, `time.Time.AppendFormat`, ... and pass the result to `Write` **immediately**.
If it fits, the bytes are already at the write end and `Write` neither grows nor allocates. Section 8 measures this with `testing.AllocsPerRun`: 0 allocations vs 1 per number for `strconv.Itoa` + `WriteString`.

### 9. Buffer vs `strings.Builder` vs `bytes.Reader`

| Type | Read | Write | Notes |
| --- | --- | --- | --- |
| `bytes.Buffer` | yes, reads **consume** | yes | `String()` copies; Unread, `ReadFrom`/`WriteTo` |
| `strings.Builder` | no | yes | `String()` does **not** copy; panics if copied after use |
| `bytes.Reader` | yes | no | `Seek`, `ReadAt`; never modifies the source slice |

Use a Builder when the result is a `string`, a Reader to read existing bytes several times or at random offsets, and a Buffer when you need both directions or `[]byte` output.

### 10. Reuse with `sync.Pool`

A pool of `*bytes.Buffer` avoids allocating a new array per request: `Get`, use, `Reset`, `Put`.
The catch: a buffer that once grew to 1 MiB keeps that array, and putting it back means the pool holds big arrays that most users do not need. Drop buffers above a limit (section 10 uses 64 KiB) instead of putting them back. `fmt` does the same for its internal printer buffers (`$GOROOT/src/fmt/print.go`).

## Run

```bash
go run .
```

The output is deterministic. The exact capacities `64` and `128` come from the bootstrap size and the allocator size classes, which are the same on all platforms; other capacities are only compared, not printed.

Expected output:

```text
== 1. zero value, Len vs Cap ==
zero:        Len=0 Cap=0
after write: Len=11 Cap=64 Available=53
read 6 "hello ":  Len=5 Cap=64 unread="world"
drained "world", next Read: n=0 err=EOF

== 2. Bytes/Next alias, String copies ==
after view[0]='X': buffer="Xbc" snapshot="abc"
Next(2)="Xb", unread="c"
after Reset+Write: Next result now "zz"
buffer now "?z!", cloned copy unaffected: "zz"

== 3. Grow and growth strategy ==
first small write: Cap=64 (bootstrap)
slide down: Len=30 Cap=64 data now at front of same array=true
reallocate: Len=70 Cap=128
Grow(1000) then 1000 bytes: Len=1000 Cap>=1000=true same array=true

== 4. Reset and Truncate ==
Truncate(5): "hello", same Cap=true
Reset:       "" Len=0, same Cap=true

== 5. WriteTo/ReadFrom and io.Copy ==
io.Copy from Buffer: 100000 bytes in 1 Write call(s), Buffer Len=0
io.Copy into Buffer: 5 bytes, 2 Read calls, first Read len>=MinRead(512)=true

== 6. UnreadByte and UnreadRune ==
ReadRune: 'h' then 'é' (size 2)
UnreadRune: <nil>
UnreadRune again: bytes.Buffer: UnreadRune: previous operation was not a successful ReadRune
ReadRune: 'é'
ReadByte: 'l', UnreadRune: bytes.Buffer: UnreadRune: previous operation was not a successful ReadRune
ReadByte: 'l', UnreadByte: <nil>
after a Write, UnreadByte: bytes.Buffer: UnreadByte: previous operation was not a successful read

== 7. do not copy a Buffer by value ==
a="hi??" b="hi??"
fix: pass and store *bytes.Buffer

== 8. AvailableBuffer + strconv.AppendInt ==
output: "123456 789012 345678 "
allocs per run: AvailableBuffer=0 Itoa+WriteString=3

== 9. Buffer vs strings.Builder vs bytes.Reader ==
Buffer: first read "go", second read "" (consumed)
Reader: first read "go", after Seek(0) "go" (source untouched)
Builder: "built" (write-only, String() shares memory)

== 10. sync.Pool reuse ==
used "request 1", returned to pool: true
used 1048576 bytes, returned to pool: false
```

## Common pitfalls

1. **Keeping a slice from `Bytes()` or `Next()`.** It is a view, not a copy. After `Reset` and new writes it shows different data (section 2 prints `"zz"` for an old `Next(2)` result).
   Copy with `bytes.Clone` or use `String()` before the buffer is modified again.
2. **Copying a Buffer by value**, for example a struct with a `bytes.Buffer` field passed by value, or `return *buf`. Both copies share and overwrite one array, and `go vet` does not catch it. Use `*bytes.Buffer`.
3. **Pooling buffers without a size limit.** One huge request makes the pool keep a huge array, and memory never goes down. Check `Cap()` before `Put`. Also never use a buffer (or a slice from it) after `Put`: another goroutine may already be writing into it.

## Exercise

Write a small line-oriented log encoder, `type Encoder struct { ... }` with `func (e *Encoder) Encode(w io.Writer, level string, msg string, fields map[string]int) error`, that writes lines like `level=info msg="user login" attempts=3 id=42`:

- Take a `*bytes.Buffer` from a `sync.Pool`, write one full line, send it with one `w.Write` call, and return the buffer to the pool unless its capacity is over 16 KiB.
- Write integers with `AvailableBuffer` + `strconv.AppendInt` and quoted strings with `strconv.AppendQuote`; print map keys in sorted order so the output is deterministic.
- Write a test that checks the output and a benchmark with `b.ReportAllocs()`; get the allocations per `Encode` as low as you can and explain each remaining one.
- Bonus: make `Encode` safe to call from many goroutines and prove it with `go test -race`.

## References

- bytes.Buffer: https://pkg.go.dev/bytes#Buffer
- Buffer.AvailableBuffer: https://pkg.go.dev/bytes#Buffer.AvailableBuffer
- Buffer.Grow: https://pkg.go.dev/bytes#Buffer.Grow
- bytes.Reader: https://pkg.go.dev/bytes#Reader
- strings.Builder: https://pkg.go.dev/strings#Builder
- io.Copy: https://pkg.go.dev/io#Copy
- strconv.AppendInt: https://pkg.go.dev/strconv#AppendInt
- sync.Pool: https://pkg.go.dev/sync#Pool
- Go 1.21 release notes (bytes): https://go.dev/doc/go1.21
- Source: https://go.dev/src/bytes/buffer.go
