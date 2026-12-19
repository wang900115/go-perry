# encoding/gob: Go's self-describing binary format

> Go version used: `go1.26.3`. The example uses only `encoding/gob` features that have existed for many releases, plus generics (Go 1.18+) for the `deepCopy` helper.

## Why learn this

`encoding/gob` is the standard library's binary format for **Go-to-Go** communication. You meet it in:

- `net/rpc` (its default codec is gob)
- Caching Go structs in Redis/memcache or on disk without writing a schema
- Snapshots and checkpoints of in-memory state (e.g. Raft snapshots in hobby projects)
- Session and cookie stores (for example `gorilla/securecookie` uses gob as its default serializer)
- The "deep copy with gob" trick

It needs no schema file and no code generation (unlike Protobuf, FlatBuffers or Cap'n Proto in this repo), but it is **Go-only**: other languages have no maintained standard decoder.

Docs: https://pkg.go.dev/encoding/gob · Design article: https://go.dev/blog/gob

## Core concepts

### 1. A gob stream is self-describing

The first time an `Encoder` sends a type, it first sends a **type definition** (field names and wire types), then the value. Later values of the same type only carry the data. The `Decoder` remembers those definitions.

Consequences (section 2 of the example):

| Pattern | Result |
| --- | --- |
| One `Encoder`, 3 `Point`s | 40 + 8 + 8 bytes |
| New `Encoder` per message | 40 + 40 + 40 = 120 bytes |
| New `Decoder` in the middle of a stream | `gob: unknown type id or corrupted data` |

Rule: **one Encoder and one Decoder per stream (per connection, per file)**. Both are safe for concurrent use, but they are tied to their stream.

A detail of the Decoder: if the reader is not an `io.ByteReader`, `NewDecoder` wraps it in a `bufio.Reader`, so it can read past the current message. Do not mix gob reads with other reads on the same `io.Reader`.

### 2. Fields are matched by name, not by position

When decoding, the receiver's struct fields are matched to the sender's by **name**:

- A field only the sender has is ignored.
- A field only the receiver has stays at its current value.
- `int`, `int8`, ..., `int64` share one wire type ("signed integer"); unsigned integers have another; floats another. So `int -> int64` is fine, but a value that does not fit (300 into `int8`) is an error at decode time.
- Incompatible types (`int` -> `string`) are an error.
- If **no field matches at all**, decode fails (`no fields matched`).
- Pointers are flattened: `*Address`, `**Address` and `Address` are the same on the wire.

This gives you simple schema evolution: add and remove fields freely, never reuse a name with a different type.

### 3. Zero values are not transmitted

A struct field holding its zero value (or a pointer to a zero value) is **omitted** from the stream. That keeps messages small, but it means the receiver cannot tell "0" from "not sent". If you decode into a struct that already holds data, the old non-zero values survive (section 4).

### 4. Interfaces need `gob.Register`

For an interface value, gob sends the **concrete type's name** and then the value. The decoder needs a name -> type table, filled by `gob.Register(Circle{})`, usually in `init()` on both sides. Without it: `gob: type not registered for interface: main.Circle`.

The name is the full type name (e.g. `main.Circle`, or the package path for other packages), so moving a type to another package breaks old data unless you use `gob.RegisterName` with a stable name.

### 5. What is encoded

- Only **exported** fields. A struct with no exported fields is an error.
- `func` and `chan` fields are ignored like unexported fields; a top-level func/chan value is an error.
- Maps, slices, arrays, strings, numbers, bools, complex numbers, nested structs.
- Types implementing `GobEncoder`/`GobDecoder` or `encoding.BinaryMarshaler`/`BinaryUnmarshaler` use those methods (in that order of preference). `time.Time` works this way. `TextMarshaler` is **not** used by gob (unlike `encoding/json` and `encoding/xml`); the source keeps it disabled for compatibility, see https://go.dev/issue/6760.
- Recursive *types* (a tree node with `[]*Node`) work; recursive *values* (cycles) are "problematic" according to the docs.

### 6. Security

The package docs say gob "is not designed to be hardened against adversarial inputs" and is outside the Go security policy. The `Decoder` only does basic size checks. Do not decode gob from untrusted clients; use it between processes you control.

## Example

`main.go` has eight sections:

1. Round trip of a struct with a slice, map, pointer and an unexported field
2. Type definitions sent once per Encoder; a new Decoder mid-stream fails
3. Schema evolution: `int -> int64`, removed/added fields, overflow, incompatible types, no matching fields
4. Zero values not sent: decoding into a reused struct keeps old values
5. Interface fields and `gob.Register`
6. What gob refuses: no exported fields, nil element in a slice, top-level nil pointer (a panic, not an error)
7. Custom encoding with `MarshalBinary`/`UnmarshalBinary`
8. Deep copy with gob, and the empty-slice-becomes-nil gotcha

```bash
go run .
```

Expected output:

```text
== 1. basic round trip ==
encoded bytes: 205
decoded: ID=7 Name=Perry Tags=[go gob] Home={City:Taipei Zip:100} Scores=map[math:90] private=""

== 2. type info is sent once per Encoder ==
message 1: 40 bytes
message 2: 8 bytes
message 3: 8 bytes
{X:1 Y:10} {X:2 Y:20} {X:3 Y:30} 
3 messages with a new Encoder each: 120 bytes
new Decoder mid-stream: gob: unknown type id or corrupted data

== 3. schema evolution ==
V1 -> V2: {ID:300 Name:Perry Nickname:} err=<nil>
V1 -> int field as string: gob: wrong type (string) for received field UserV1.ID
V1 -> ID int8 (300 overflows): value for "ID" out of range
V1 -> no common fields: gob: type mismatch: no fields matched compiling decoder for Unrelated

== 4. zero values are not sent ==
decoded into reused struct: {Retries:5 Debug:true Name:prod}
decoded into fresh struct:  {Retries:0 Debug:false Name:prod}
all-zero struct encode err: <nil> bytes: 56

== 5. interface values need gob.Register ==
before Register: gob: type not registered for interface: main.Circle
main.Circle area=3
main.Rect area=6

== 6. what gob refuses ==
no exported fields: gob: type main.OnlyPrivate has no exported fields
func field ignored, err: <nil>
nil pointer inside slice: gob: encodeArray: nil element
top-level nil pointer: panic: gob: cannot encode nil pointer of type *main.Point

== 7. custom encoding via BinaryMarshaler ==
payload contains "23.5": true
decoded: s1 tenths=235

== 8. deep copy via gob ==
orig: [x] Taipei | copy: [changed] Tainan
empty slice after copy is nil: true
```

## Common pitfalls

1. **Reusing the destination struct.** Zero values are not sent, so `Decode(&cfg)` into an old `cfg` keeps stale non-zero fields (`Retries:5 Debug:true` above). Decode into a fresh zero value, or reset it first.
2. **One Encoder/Decoder per message on a stream.** A new Encoder per message wastes bytes (type info every time) but still works if each message is read by its own new Decoder; a new Decoder in the *middle* of a stream that was written by one Encoder fails. Keep exactly one of each per connection.
3. **Forgetting `gob.Register` for interface values**, or registering on only one side. It is an error at encode time on the sender and at decode time on the receiver. Moving or renaming the type also changes the registered name.

Also worth remembering: a nil element in a slice of pointers is an error, a top-level nil pointer panics, and an empty non-nil slice decodes as `nil`.

## Exercise

Write a tiny key-value "snapshot" store:

- `type Store struct { Data map[string]Entry }` where `Entry` has `Value any` and `UpdatedAt time.Time`.
- `Save(w io.Writer) error` and `Load(r io.Reader) (*Store, error)` using gob. Values can be `int`, `string` or a struct of your own.
- Write three snapshots to **one** file with one Encoder, then read them back in a loop until `io.EOF`.
- Then add a field `Version int` to `Entry`, and load a file written before the change. What happens to `Version`? What happens if you change `UpdatedAt` to a `string`?
- Bonus: compare the file size against `encoding/json` for 1,000 entries.

## References

- https://pkg.go.dev/encoding/gob
- https://go.dev/blog/gob
- https://pkg.go.dev/net/rpc
