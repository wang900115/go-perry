<p align="center">
  <img src="https://lh3.googleusercontent.com/d/1PyOdY6ynrZSK88chCXBWVUUpoVymLGTm" alt="go-perry Logo" width="220"/>
</p>

# go-perry

> [!NOTE]
> **This repository is archived and no longer maintained.**
> It is kept as a read-only reference. The examples are learning material, not production code: third-party dependencies are not updated anymore and may have known vulnerabilities. Topics that rely on external services (Kafka, RabbitMQ, Redis, databases, ...) need those services to run.

A collection of Golang experiments, and topic-based examples.
Each directory generally represents a technical topic, implementation exercise, or experiment focused on a specific Go mechanism.

## Topics

### 🧠 Runtime Internals

| Directory | Description |
| --- | --- |
| `assembly` | Experiments involving assembly, CPU registers, instructions, and memory models. |
| `bce` | Bounds Check Elimination experiments. |
| `build_tag` | Go build tags and conditional compilation examples. |
| `dump` | Program dump generation and debugging experiments. |
| `escape` | Escape analysis and memory allocation experiments. |
| `linkname-demo` | Experimental examples using `//go:linkname`. |
| `nosplit-demo` | Experiments with `//go:nosplit`. |
| `pin_thread` | Experiments involving goroutines and OS thread binding. |
| `reflect` | Go reflection experiments. |
| `runtime` | Go runtime concepts and runtime behavior experiments. |
| `unsafe` | `unsafe` package and low-level memory experiments. |
|`coroutine` | Asymmetric coroutines and single-thread register-swapping experiments via raw runtime primitives. |
| `swisstable` | Go 1.24 version's hashmap mechanism |
| `unique` | Experiments with the `unique` package for canonicalization (interning) and fast O(1) comparisons. |
| `weak_pointer` | Go 1.24 `weak` package: weak pointers that do not keep objects alive, combined with `runtime.AddCleanup` for a GC-aware cache. |
| `interface_values` | Interface values as (type, data) word pairs: `eface`/`iface` and itabs, boxing copies and allocations, type assertions and type switches, run-time panics when comparing uncomparable dynamic types, the typed-nil trap, and compile-time satisfaction checks. |
| `build_info` | Go build metadata experiments, including debug.ReadBuildInfo, VCS revision, vcs.modified, ldflags, reproducible builds, and build provenance. |

### 🧵 Concurrency Patterns

| Directory | Description |
| --- | --- |
| `async` | Asynchronous processing patterns, including producers, consumers, and background tasks. |
| `barrier` | Goroutine synchronization using barriers. |
| `channel` | Basic Go channel examples. |
| `channel_buffered` | Buffered channel examples. |
| `channel_unbuffered` | Unbuffered channel examples. |
| `context` | Cancellation, timeouts, and value propagation using Go context. |
| `errgroup` | Managing goroutines and collecting errors with `errgroup`. |
| `generator` | Generator patterns and goroutine-based generators. |
| `goroutine_confinement` | Goroutine confinement patterns for controlling access to shared data. |
| `goroutine_mutex` | Goroutine synchronization using mutexes. |
| `orDone&T` | Pipeline patterns such as `orDone` and `tee`. |
| `pipeline` | Pipeline-based concurrent data processing. |
| `pool` | Resource pool and worker pool patterns. |
| `singleflight` | Request deduplication using `singleflight`. |
| `sync_cond` | Condition variables with `sync.Cond`: `Wait`/`Signal`/`Broadcast` and a bounded queue built on two conds. |
| `sync_map` | `sync.Map` examples. |
| `sync_once` | `sync.Once` and Go 1.21 `OnceFunc`/`OnceValue`/`OnceValues`: one-time lazy init, its atomic fast path, and panic/error caching behavior. |
| `sync_atomic` | `sync/atomic` typed atomics: lock-free counters, CAS loops, `atomic.Pointer` copy-on-write config hot-swap, and Go 1.23 `Or`/`And` flags. |
| `sync_waitgroup` | `sync.WaitGroup` in depth: the `Add`/`Done`/`Wait` contract and Go 1.25 `wg.Go`, why `Add` must happen before `go` and `Wait`, the negative counter panic, copying (`go vet` copylocks) vs `*sync.WaitGroup`, reuse after `Wait`, race-free result collection, semaphore-bounded concurrency, and why a panic in `wg.Go` still crashes the program. |
| `select_semantics` | How `select` works: blocking and timeouts, uniform random choice among ready cases (no source-order priority), `default` for non-blocking send/receive, eager evaluation of all case expressions, nil channels to disable cases when merging, closed channels as busy-loop traps, nested-select priority, and `break` leaving only the `select`. |
| `time_timer` | `time.Timer`/`Ticker`/`AfterFunc` and the Go 1.23 timer semantics: synchronous timer channels, no stale values after `Stop`/`Reset`, dropped ticks. |
| `worker_pool` | Worker pool pattern examples. |
| `workerpool` | Additional worker pool implementations and experiments. |

### ⚡ Performance

| Directory | Description |
| --- | --- |
| `benchmark` | Go benchmarks, CPU profiling, and memory profiling experiments. |
| `cache` | Cache implementations and cached HTTP client examples. |
| `falseshare` | False sharing and CPU cache performance experiments. |
| `ratelimit` | Rate limiting implementations and performance-related examples. |
| `memcache` | Memcache usage and caching experiments. |
| `zero-copy` | Linux zero-copy mechanisms and kernel data paths |
| `directio` | Direct I/O experiments bypassing the OS page cache. |

### 🌐 Networking

| Directory | Description |
| --- | --- |
| `gorilla_websocket` | WebSocket server and client examples using gorilla/websocket. |
| `grpc` | gRPC client/server examples with Protocol Buffers. |
| `graphql` | GraphQL server examples. |
| `multipartload` | Multipart file upload client/server examples. |
| `http_servemux` | Go 1.22+ `net/http.ServeMux` routing: method patterns, `{id}`/`{path...}`/`{$}` wildcards, `PathValue`, most-specific-wins precedence, automatic 405 with `Allow`, redirects, registration-time conflict panics, and Go 1.23 `r.Pattern`. |
| `net_url` | `net/url`: parsing into `Scheme`/`Host`/`Path`/`RawQuery`, `Hostname`/`Port` and `Redacted`, `Query()` returning a fresh `url.Values` copy and sorted `Encode`, `PathEscape` vs `QueryEscape` (`%20` vs `+`), building with `URL{}`/`JoinPath`/`Values`, RFC 3986 `ResolveReference`, and lenient `Parse` pitfalls (`localhost:8080`, scheme-less hosts) with http(s) validation. |
| `net_netip` | IP addresses as values with `net/netip`: comparable `netip.Addr` (map keys, `==`) vs the `net.IP` byte slice, strict `ParseAddr`, IPv4 vs IPv6 vs IPv4-mapped (`Unmap`), zones, numeric `Compare`/sorting, `IsPrivate`/`IsLoopback`/... classification, `Prefix` (`Contains`, `Masked`, `Overlaps`), `AddrPort`, `Next`/`Prev`, `net.IP` conversion, and a CIDR allowlist. |
| `httputil_reverseproxy` | Reverse proxies with `net/http/httputil.ReverseProxy`: the request pipeline, legacy `Director` (`NewSingleHostReverseProxy`) vs Go 1.20 `Rewrite`/`ProxyRequest`, `SetURL` path joining and Host rewriting, `SetXForwarded` vs spoofed `X-Forwarded-For`, hop-by-hop headers and the `Connection` header stripping trick, `ModifyResponse`/`ErrorHandler`, and immediate flushing for SSE. |

### 🔗 Distributed Systems

| Directory | Description |
| --- | --- |
| `breakcircut` | Circuit breaker pattern experiments for distributed services. |
| `kafka` | Kafka producer, consumer, and worker examples. |
| `rabbitmq` | RabbitMQ producer and consumer examples. |
| `redis_lock` | Redis distributed lock examples. |
| `p2p` | Peer-to-peer networking experiments. |
| `ipfs` | IPFS and decentralized storage experiments. |
| `otel` | OpenTelemetry distributed tracing across services, including TraceID, SpanID, parent-child relationships, and context propagation. |
| `logical_clock`| Including distributed common clock with lamport and vector and interval tree. |
| `detector` | Version Vector experiments, including causal history tracking, Dotted Version Vectors, and causal/concurrent event detection in distributed systems. |

### 💽 Storage

| Directory | Description |
| --- | --- |
| `lsm` | LSM Tree storage engine experiments. |
| `gorm` | GORM examples, including models, migrations, and database operations. |
| `memcache` | Memcache usage examples. |
| `cache` | Cache implementations and cached HTTP client examples. |

### 🧮 Data Structures

| Directory | Description |
| --- | --- |
| `alogrithm` | Algorithms and data structures, including search, sort, and structural topics. |
| `sort` | Sorting algorithms and sorting examples. |
| `boomfilter` | Bloom Filter implementation examples. |
| `iter` | Iterator patterns and iterator-style programming. |
| `generic_hash` | Generic hash table implementation and hash-based data structure experiments. |
| `slice_internals` | How slices work: header (ptr/len/cap), shared backing arrays, `append` aliasing and the `s[lo:hi:max]` / `slices.Clip` fix, `runtime.growslice` growth and size classes, Go 1.22 `slices.Delete` tail zeroing, and memory retention by sub-slices. |
| `string_utf8` | Strings as read-only bytes: `len` vs rune count, `range` decoding UTF-8, invalid bytes and `U+FFFD`, `[]byte`/`[]rune` conversion costs, rune-safe truncation, `strings.Builder` vs `+=`, and combining characters. |
| `regexp_re2` | Regular expressions with the RE2 engine: unanchored matching, the `Find(All)?(String)?(Submatch)?(Index)?` family, named groups, `${name}` replacements and the `$1x` pitfall, leftmost-first vs `Longest()`, flags, no backreferences/lookaround, linear-time matching, `QuoteMeta`, and concurrent use. |
| `generics_constraints` | Generics: type parameters and inference, constraints as type sets (`any`, `comparable`, `cmp.Ordered`, unions, `~`), the `S ~[]E` pattern, generic types whose methods cannot add type parameters, inference limits, `comparable` run-time panics with interfaces, and Go 1.26 self-referential constraints. |
| `map_semantics` | Map language semantics: `nil` map reads vs write panics, pointer-like sharing and `maps.Clone`, comma-ok lookups, randomized iteration order and `slices.Sorted(maps.Keys(m))`, non-addressable elements, mutation during `range`, NaN keys and `clear`, the set idiom, and the unrecoverable concurrent-write fatal error. |
| `container_heap` | Priority queues with `container/heap`: the `heap.Interface` contract (your `Push`/`Pop` only grow/shrink the slice), `Init`/`Push`/`Pop` costs, index tracking for `heap.Fix`/`heap.Remove`, the direct `h.Push` pitfall, unstable ordering and sequence-number tie-breaks, and a bounded top-K min-heap. |

### 📦 Serialization

| Directory | Description |
| --- | --- |
| `protobuf` | Protocol Buffers serialization and code generation examples. |
| `messagepack` | Binary serialization and deserialization using MessagePack. |
| `flatbuffer` | Schema-based binary serialization with direct buffer access. |
| `capProto` | Cap'n Proto schema-based binary serialization and generated Go code examples. |
| `cbor` | CBOR and Canonical CBOR serialization examples, including deterministic encoding and hashing. |
| `convert` | Type conversion and data format conversion examples. |
| `encoding_binary` | `encoding/binary`: big- vs little-endian `PutUint32`/`AppendUint32`, fixed-size struct `Write`/`Read` and why `int` is rejected, `binary.Size` vs `unsafe.Sizeof` padding, Go 1.23 `Encode`/`Decode`/`Append`, uvarint and zigzag varint sizes, `Uvarint` `n` error signalling, and capped length-prefixed framing. |
| `encoding_csv` | `encoding/csv` (RFC 4180): quoted fields with commas, `""` and newlines, CRLF normalization, streaming `Read` with `FieldPos`/`InputOffset`, `FieldsPerRecord` and `ErrFieldCount` returning the record, `*ParseError` with `LazyQuotes`, `ReuseRecord` aliasing, the Excel UTF-8 BOM, and the buffered `Writer` (`Flush`/`Error`, `UseCRLF`). |
| `encoding_base64` | `encoding/base64` and `encoding/hex`: the four base64 variants (`+/` vs `-_`, padded vs raw) and why JWT needs `RawURLEncoding`, `CorruptInputError` offsets, exact `EncodedLen` vs upper-bound `DecodedLen` and `dst[:n]`, ignored `\r\n`, `NewEncoder` needing `Close`, `Strict()` and non-canonical padding bits, Go 1.22 `AppendEncode`/`AppendDecode`, and hex `ErrLength`/`InvalidByteError`/`Dump`. |
| `encoding_xml` | `encoding/xml`: struct tags (`XMLName`, `,attr`, `a>b` paths, `,chardata`, `,innerxml`, `,comment`), case-sensitive matching and silently ignored unknown elements, streaming with `Decoder.Token` + `DecodeElement`, namespaces matched by URI, `TextMarshaler` attributes, `CharsetReader`/`Strict`/`HTMLEntity`, `*xml.SyntaxError`, and incremental `Encoder` output. |
| `encoding_gob` | `encoding/gob`: self-describing Go-to-Go binary streams (type definitions sent once per `Encoder`, one Encoder/Decoder per stream), fields matched by name for schema evolution (`int -> int64`, overflow and incompatible-type errors), zero values not transmitted and the reused-struct trap, `gob.Register` for interface values, refused values (no exported fields, nil slice elements, top-level nil pointer panic), `MarshalBinary` custom encoding, and deep copy. |

### 🔐 Security

| Directory | Description |
| --- | --- |
| `jwt` | JWT authentication and authorization examples. |
| `paseto` | PASETO authentication and security examples. |
| `schnorr` | Schnorr signatures and cryptography-related examples. |
| `cert` | X.509 certificate parsing and inspection examples. |
| `pqc` | Post-quantum cryptography examples using ML-KEM for shared-secret establishment and ML-DSA for digital signatures. |
| `crypto_hmac` | Hashing with `crypto/sha256` and authentication with `crypto/hmac`: `Sum256` vs streaming `hash.Hash`, `Sum(b)` appending and `Reset`, why `sha256(key||msg)` is unsafe (length extension), constant-time `hmac.Equal` on decoded bytes, and webhook signature verification with timestamp replay protection. |
| `crypto_aesgcm` | Authenticated encryption with AES-GCM (`crypto/aes` + `crypto/cipher`): 16/24/32-byte keys, the `cipher.AEAD` `Seal`/`Open` append API and the `nonce||ciphertext||tag` layout, tamper and truncation detection, additional data (AAD) binding ciphertexts to their context, why nonce reuse leaks plaintext (CTR keystream XOR), Go 1.24 `NewGCMWithRandomNonce`, and a base64url cookie box. |
| `os_root` | Go 1.24/1.25 `os.Root`: traversal-resistant file access that blocks `../` and symlink escapes, compared with naive `filepath.Join` and `filepath.IsLocal`. |

### ⚙️ System Programming

| Directory | Description |
| --- | --- |
| `file_tracker` | Tracking filesystem events through kernel notifications. |
| `ebpf` | eBPF examples for tracing process execution and filtering network packets at the kernel level. |
| `iouring` | Linux `io_uring` experiments using `liburing`, including asynchronous TCP I/O. |
| `os_exec` | Running child processes with `os/exec`: no shell (literal args), `Output`/`CombinedOutput`/`Run` with buffers, `*exec.ExitError` and `ExitCode`, `Env` and `Stdin`, streaming via `StdoutPipe` before `Wait`, `CommandContext` timeouts and Go 1.20 `WaitDelay`, `ErrNotFound`/`ErrDot`, and portable self re-exec. |

### 🏗️ Application Patterns

| Directory | Description |
| --- | --- |
| `decorator` | Decorator design pattern examples. |
| `dependency` | Dependency injection and dependency design examples. |
| `background_faktory` | Distributed background job examples using Faktory. |
| `background_gocraft` | Distributed background job examples using gocraft/work. |
| `gocron` | Scheduled job examples using gocron. |
| `logger` | Logging and file output examples. |
| `rss` | RSS generation and parsing examples. |
| `test` | Go testing examples and experiments. |
| `embed-demo` | Examples using Go's `embed` feature. |
| `error_wrapping` | Error wrapping with `%w`, `errors.Is`/`As`, Go 1.26 `errors.AsType`, custom `Is`/`Unwrap`, multi-error trees via `errors.Join`, and the typed-nil pitfall. |
| `defer_panic_recover` | `defer` order and argument evaluation, `panic`/`recover` rules, converting panics to errors with named results, `panic(nil)` (`*runtime.PanicNilError`), `runtime.Goexit`, and recovering inside goroutines. |
| `io_reader_writer` | `io.Reader`/`io.Writer` contracts (data returned with `io.EOF`), custom readers and writers, `TeeReader`/`MultiWriter`/`LimitReader`, the `WriterTo` fast path in `io.Copy`, and `io.Pipe` with `CloseWithError`. |
| `io_fs` | Read-only file trees with `io/fs`: the one-method `fs.FS`, slash-separated `fs.ValidPath` names on every OS, optional `ReadFileFS`/`ReadDirFS`/`StatFS` interfaces and helper fallbacks, `fs.WalkDir` with `SkipDir`/`SkipAll`, `fs.Glob` (no `**`) and `fs.Sub`, `fstest.MapFS`/`fstest.TestFS`, and `os.DirFS` (`ErrInvalid`, no symlink sandbox). |
| `bufio_scanner` | Buffered I/O with `bufio`: `Scanner` lines/words (CRLF, missing final newline), custom `SplitFunc` with `ErrFinalToken`, the 64 KiB `ErrTooLong` limit and `Scanner.Buffer`, `Bytes()` aliasing, `Reader.Peek`/`ReadString`, and `Writer` buffering and `Flush`. |
| `bytes_buffer` | `bytes.Buffer` in depth: zero value, read offset vs write end (`Len`/`Cap`/`Available`), `Bytes`/`Next` aliasing vs `String` copying, `Grow` and the growth strategy (64-byte bootstrap, slide down, 2x reallocation), `Reset`/`Truncate` keeping capacity, `WriteTo`/`ReadFrom` in `io.Copy`, `UnreadByte`/`UnreadRune` rules, the copy-by-value bug, Go 1.21 `AvailableBuffer` with `strconv.AppendInt`, Buffer vs `strings.Builder` vs `bytes.Reader`, and `sync.Pool` reuse with a size limit. |
| `compress_gzip` | Streaming compression with `compress/gzip`: the RFC 1952 header/DEFLATE/trailer layout, why only `Close` writes the CRC-32 trailer (not `Flush`), header `Name`/`Comment`/`ModTime` set before the first `Write`, `ErrChecksum` reported only at EOF and `ErrHeader`, multistream members with `Multistream(false)`/`Reset`, compression levels, `io.Pipe` streaming, and capping output against decompression bombs. |
| `archive_zip` | ZIP archives with `archive/zip`: local headers vs the central directory written only by `Writer.Close`, `NewReader` needing `io.ReaderAt` + size, `Store` vs `Deflate` and directory entries, CRC-32 `ErrChecksum` at EOF, zip slip with `filepath.IsLocal` and `GODEBUG=zipinsecurepath=0`/`ErrInsecurePath`, `*zip.Reader` as `fs.FS`, Go 1.22 `Writer.AddFS`, and capping decompressed size. |
| `slog_structured` | Structured logging with `log/slog`: Text/JSON handlers, typed attrs, `With`/`WithGroup`, `LevelVar` dynamic levels, lazy and redacted values via `LogValuer`, a context-aware custom `Handler`, and Go 1.26 `NewMultiHandler`. |
| `json_encoding` | `encoding/json` struct tags, Go 1.24 `omitzero` vs `omitempty`, custom `MarshalJSON`/`UnmarshalJSON`, `json.RawMessage` tagged unions, `DisallowUnknownFields`, and large-number precision with `UseNumber`. |
| `text_template` | `text/template` and `html/template`: actions, whitespace trimming, pipelines, `FuncMap`, `define`/`block` with `Clone`, `missingkey=error`, partial output on errors, and context-aware auto-escaping. |
| `struct_embedding` | Struct embedding as composition: field/method promotion, method sets when embedding `T` vs `*T`, shadowing is not overriding, the depth rule and ambiguous selectors, embedding an interface as a decorator, the `sync.Mutex` API leak, and JSON flattening. |
| `closures_loopvar` | Closures capture variables, not values: heap-allocated closure state, capture-by-value optimization, Go 1.22 per-iteration loop variables and 3-clause copy semantics, goroutines in loops, method values and `defer` evaluating early, and the `go.mod` version gate. |
| `time_values` | `time.Time` values: reference-time layouts and silent layout mistakes, `Parse` vs `ParseInLocation`, the monotonic clock reading and `Round(0)`, `Equal` vs `==` and map keys, `AddDate` normalization, DST-aware `Add` vs `AddDate`, and embedding `time/tzdata` for Windows. |
| `fmt_formatting` | `fmt` verbs and flags (`%+v`/`%#v`, width/precision, `%*d`, `%[n]`), the Formatter -> GoStringer -> error -> Stringer lookup order, pointer-receiver `String()` and method sets, recovered panics and nil receivers, `%!verb(...)` error strings, avoiding `String()` recursion, and custom `fmt.Formatter` with `fmt.FormatString`. |
| `flag_cli` | Command-line parsing with `flag`: `NewFlagSet` with `ContinueOnError`, `--`/`-x=v` syntax, parsing stops at the first positional, the `-v false` boolean trap, custom `flag.Value` repeatable flags, `Func`/`BoolFunc`/`TextVar`, `Visit` vs `VisitAll`, `ErrHelp`, and subcommands. |
| `text_tabwriter` | Aligned CLI tables with `text/tabwriter`: `NewWriter` parameters (`minwidth`, `tabwidth`, `padding`, `padchar`), the mandatory `Flush`, tab-terminated vs tab-separated cells, contiguous column blocks broken by short or blank lines, `AlignRight` needing a trailing tab, `\f` sections and the `Debug` flag, when buffered output is emitted, rune-based widths that break with fullwidth/CJK text, combining marks and ANSI colors, and `Escape` with `StripEscape`. |
| `strconv_parsing` | `strconv` conversions: `Atoi` vs `ParseInt(s, base, bitSize)`, base-0 prefixes and `_`, clamped values with `ErrRange`, `*NumError` with `errors.Is`/`As`, `ParseFloat` overflow vs silent underflow, shortest round-trip `FormatFloat` and float32 `bitSize`, strict `ParseBool`, `Quote`/`Unquote`, and allocation-free `Append*`. |
| `math_rand_v2` | Pseudo-random numbers with `math/rand/v2`: runtime-seeded concurrency-safe top-level functions and no `Seed`, reproducible `PCG`/`ChaCha8` generators, per-goroutine `*rand.Rand`, generic `rand.N` for `time.Duration` jitter, modulo bias vs unbiased `IntN`, `Shuffle`/`Perm`, weighted picks, `IntN(0)` panics, and `crypto/rand.Text` for secrets. |
| `iota_enums` | Constants and enums: `iota` resetting per `const` block and counting ConstSpec lines, `_` skips, `1 << iota` flags and `1 << (10 * iota)` sizes, implicit repetition, untyped arbitrary-precision constants vs typed ones, defined enum types with a hand-written `String()`, the zero value as an invalid sentinel, validating outside input because Go enums are open, bit-flag `Has`/`Set`/`Clear`, and `TextMarshaler`/`TextUnmarshaler` for JSON names. |
| `go_ast` | Reading and rewriting Go source with `go/token`, `go/parser`, `go/ast` and `go/format`: `FileSet` and compact `token.Pos`, `ParseFile`/`ParseExpr`, precedence in the tree shape, `ast.Inspect` (`f(nil)` on exit) vs Go 1.23 `ast.Preorder` vs Go 1.25 `ast.PreorderStack`, comments only with `ParseComments`, `scanner.ErrorList` with a partial AST and `AllErrors`, a tiny linter, and why a syntax-only rename needs `go/types`. |
| `math_big` | Arbitrary-precision arithmetic with `math/big`: the receiver-is-destination API (`z.Add(x, y)`), aliasing and allocation-free reuse, why shallow copies of `big.Int` share words (use `Set`), `Cmp` instead of `==`, truncated `Quo`/`Rem` vs Euclidean `Div`/`Mod`, base-0 `SetString`, exact `big.Rat` for money and `FloatString` rounding, `big.Float` precision in bits and `Acc`, and `Exp`/`ProbablyPrime` (not constant-time). |

The topic list is final. The repository is archived, so new topics and pull requests are no longer accepted; fork it if you want to keep experimenting.

## Contributing

> The repository is archived: pull requests can no longer be opened. The guide below is kept for reference and for forks.

Contributions are welcome.

You are not limited to improving existing examples. You are encouraged to create your own concept, experiment, or technical topic.

The recommended workflow is to fork then create a feature branch:

```bash
git checkout -b feature/<your-concept>
```

For example:

```bash
git checkout -b feature/tracing
```

After implementing and documenting your concept, open a Pull Request.

See [CONTRIBUTING.md](CONTRIBUTING.md) for the contribution workflow and guidelines.

## Authors

Contributors can add their name and ID to [AUTHORS.md](AUTHORS.md).

The author list is intended to give credit to everyone who contributes to the project.

## Philosophy

The goal of `go-perry` is not simply to collect finished code.

It is a place to:

- Experiment
- Build
- Document
- Share

A small idea can become a new topic.

**Create your own concept. Implement it. Document it. Share it.**