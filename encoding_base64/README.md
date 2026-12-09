# encoding_base64

`encoding/base64` and `encoding/hex`: Std vs URL alphabets and padded vs Raw encodings, `CorruptInputError` offsets, ignored `\r`/`\n`, `Strict()` canonical decoding, `EncodedLen`/`DecodedLen` and `dst[:n]`, Go 1.22 `AppendEncode`, streaming `NewEncoder` that needs `Close`, hex `ErrLength`/`InvalidByteError`/`Dump`, and `[]byte` as base64 in JSON.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson, expected output, pitfalls and an exercise.
