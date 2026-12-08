# encoding_base64

Bytes as text with `encoding/base64` and `encoding/hex`.

- Four variants: `StdEncoding`, `URLEncoding`, `RawStdEncoding`, `RawURLEncoding`. Only chars 62/63 (`+/` vs `-_`) and `=` padding differ.
- The wrong variant fails with `base64.CorruptInputError` (a byte offset). JWT/PASETO use `RawURLEncoding`.
- `EncodedLen` is exact; `DecodedLen` is an upper bound for padded input. Always use `dst[:n]` after `Decode`.
- The decoder skips `\r`/`\n` but not spaces; `Strict()` rejects non-zero padding bits (`QR==`).
- `NewEncoder` keeps a partial group until `Close`.
- Go 1.22 `AppendEncode`/`AppendDecode`; hex `ErrLength`, `InvalidByteError` and `Dump`.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
