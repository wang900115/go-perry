# encoding_gob

Go-to-Go binary serialization with `encoding/gob`.

- Self-describing streams: type definitions are sent once per `Encoder`; one Encoder/Decoder per stream.
- Fields matched by name: added/removed fields, `int -> int64`, overflow and incompatible-type errors.
- Zero values are not transmitted, so decoding into a reused struct keeps stale values.
- Interface values need `gob.Register`.
- What gob refuses: no exported fields, nil elements in slices, top-level nil pointers (panic).
- Custom encoding via `MarshalBinary`/`UnmarshalBinary`, and deep copy via gob.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
