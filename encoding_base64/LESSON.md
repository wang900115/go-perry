# encoding/base64 and encoding/hex: Bytes as Text

> Go version used: `go1.26.3`. Everything in the example works on Go 1.22+ (`AppendEncode`/`AppendDecode` were added in Go 1.22).

## Why learn this

Binary data often has to travel through channels that only carry text:

- JWT / PASETO tokens (`header.payload.signature`, each part is unpadded base64url), see `jwt` and `paseto`
- HTTP `Authorization: Basic` headers, `data:` URLs, email attachments (MIME), PEM certificates (see `cert`)
- Binary fields in JSON: `encoding/json` encodes `[]byte` as standard base64 (see `json_encoding`)
- Hashes, IDs and keys printed as hex (`sha256sum`, Git commit IDs), and hex dumps when debugging binary protocols (see `encoding_binary`)

Most bugs here come from picking the wrong **variant**, getting **padding** wrong, or slicing **decode buffers** wrong.

Docs: https://pkg.go.dev/encoding/base64 · https://pkg.go.dev/encoding/hex · RFC 4648: https://www.rfc-editor.org/rfc/rfc4648

## Core concepts

### 1. How base64 works

Every 3 input bytes (24 bits) are split into four 6-bit values, and each value is one character from a 64-character alphabet.
Output is 4/3 of the input size (+33%). If the input length is not a multiple of 3, the last group is padded with `=` (1 byte -> `xx==`, 2 bytes -> `xxx=`).

Base64 is an **encoding, not encryption**: anyone can decode it.

### 2. The four predefined encodings

| Variable | Chars 62/63 | Padding | Typical use |
| --- | --- | --- | --- |
| `StdEncoding` | `+` `/` | `=` | MIME, PEM, `encoding/json` `[]byte`, Basic auth |
| `URLEncoding` | `-` `_` | `=` | URL/file-name safe, padded |
| `RawStdEncoding` | `+` `/` | none | |
| `RawURLEncoding` | `-` `_` | none | JWT, PASETO, WebAuthn |

Only the last two alphabet characters and the padding differ, so most inputs encode identically in all four.
That is why the wrong choice passes tests with short ASCII strings and fails later in production.
You can also build your own with `base64.NewEncoding(alphabet)` and `.WithPadding(base64.NoPadding)`.

### 3. Decoding rules (from the source, `$GOROOT/src/encoding/base64/base64.go`)

- A character outside the alphabet, or wrong/missing padding for a padded encoding, returns `base64.CorruptInputError`, an `int64` byte offset of the problem.
- `\r` and `\n` are **skipped** anywhere in the input (so 76-column MIME text decodes directly). Spaces and tabs are **not** skipped.
- By default the unused low bits of the last character are ignored, so `QQ==` and `QR==` both decode to `"A"`. `Encoding.Strict()` rejects the non-canonical form. This matters if you compare or hash the *encoded* form.

### 4. Buffer sizes

- `EncodedLen(n)` is the exact output length.
- `DecodedLen(n)` is the exact length for unpadded encodings, but only an **upper bound** for padded ones: it does not know how many `=` there are.
- `Decode(dst, src)` returns `n`, the number of bytes written. Always use `dst[:n]`. `DecodeString`/`EncodeToString` allocate and size for you.
- Go 1.22 added `AppendEncode(dst, src)`/`AppendDecode(dst, src)` (also in `encoding/hex`), which append to an existing slice like `strconv.Append*` (see `strconv_parsing`).

### 5. Streaming

`NewEncoder(enc, w)` returns an `io.WriteCloser`. It can only emit full 3-byte groups, so it keeps up to 2 leftover bytes in its buffer.
**`Close` flushes the final group and padding**; it does not close `w`. `NewDecoder(enc, r)` returns an `io.Reader` (see `io_reader_writer`).

### 6. encoding/hex

Each byte becomes 2 characters (`0-9a-f`), so output is 2x the input. `EncodeToString` writes lowercase, and decoding accepts both cases.
Decoding returns `hex.ErrLength` for an odd length and `hex.InvalidByteError` for a non-hex character.
`hex.Dump` gives the `hexdump -C` style view, and `hex.Dumper(w)` streams it.

## Example

`main.go` (run with `go run .`). The output is deterministic.

Expected output:

```text
== 1. four variants ==
StdEncoding    "+/+/" "+/8="
URLEncoding    "-_-_" "-_8="
RawStdEncoding "+/+/" "+/8"
RawURLEncoding "-_-_" "-_8"

== 2. wrong variant -> CorruptInputError ==
segment: eyJzdWIiOiJwZXJyeT8-In0
StdEncoding    error: illegal base64 data at input byte 19 (offset 19)
URLEncoding    error: illegal base64 data at input byte 20 (offset 20)
RawURLEncoding ok: {"sub":"perry?>"}

== 3. EncodedLen / DecodedLen / n ==
"a"   -> "YQ==" EncodedLen=4 DecodedLen=3 n=1 dst="a\x00\x00" dst[:n]="a" err=<nil>
"ab"  -> "YWI=" EncodedLen=4 DecodedLen=3 n=2 dst="ab\x00" dst[:n]="ab" err=<nil>
"abc" -> "YWJj" EncodedLen=4 DecodedLen=3 n=3 dst="abc" dst[:n]="abc" err=<nil>
RawStd DecodedLen(3) = 2 (exact for unpadded)

== 4. newlines are ignored, spaces are not ==
CRLF-wrapped: "Hello, Gopher!" err=<nil>
with space:   err=illegal base64 data at input byte 8

== 5. streaming encoder needs Close ==
before Close: "R29waGVy"
after  Close: "R29waGVyIQ=="
decoded back: "Gopher!" err=<nil>
to stdout:    aGk=

== 6. Strict ==
QQ== lax="A" err=<nil> | strict="A" err=<nil>
QR== lax="A" err=<nil> | strict="" err=illegal base64 data at input byte 2

== 7. AppendEncode / AppendDecode (Go 1.22) ==
Authorization: Basic cGVycnk6czNjcmV0
user=perry err=<nil>

== 8. encoding/hex ==
EncodeToString: deadbeef
DecodeString("DEADbeef"): de ad be ef err=<nil>
odd length: err=encoding/hex: odd length hex string (ErrLength=true)
bad char:   err=encoding/hex: invalid byte: U+007A 'z' (InvalidByteError=true)
00000000  48 65 6c 6c 6f 2c 20 47  6f 70 68 65 72 21 00 01  |Hello, Gopher!..|
```

What to notice:

- Section 1: the 3-byte input differs in all four variants, the 2-byte one shows the padding difference.
- Section 2: the JWT-style segment fails with `StdEncoding` (`-` is not in its alphabet) and with `URLEncoding` (no `=` padding at the end). Only `RawURLEncoding` decodes it.
- Section 3: `dst` has trailing zero bytes; only `dst[:n]` is the real data.
- Section 5: `"!"` (the 7th byte) is missing until `Close`.

## Common pitfalls

1. **Using `StdEncoding` for JWT/URL data, or a padded encoding for unpadded data.** Tests often pass because short ASCII rarely produces `+`, `/`, `-` or `_`, or happens to have a length divisible by 3.
   Read the spec of the format (JWT: RFC 7515 says base64url without padding) and test with random bytes of every length mod 3.
2. **Using `dst` instead of `dst[:n]` after `Decode`.** With padded input `DecodedLen` overestimates, so the extra zero bytes end up in your data, and a hash or signature check on them fails.
3. **Forgetting `Close` on `NewEncoder`.** The last 1-2 bytes and the padding are never written, so the output is silently truncated. `defer w.Close()` is not enough if you read the buffer before the function returns. Call `Close` first and check its error.
4. (Bonus) **Treating base64 as security.** `Authorization: Basic` is plaintext without TLS. Also, if you compare tokens in their *encoded* form, a non-canonical encoding (`QR==`) can bypass a string blocklist. Compare decoded bytes, or decode with `Strict()`.

## Exercise

Write a tiny JWT inspector, `func Inspect(token string) (header, payload map[string]any, err error)`, without any third-party library:

- Split the token on `.` and require exactly 3 parts.
- Decode the header and payload with the right encoding, then `json.Unmarshal` them (see `json_encoding`).
- Some systems wrongly send padded base64url. Accept that too, but report it as a warning instead of failing.
- Return errors that say **which part** failed and at **which byte offset** (use `errors.As` with `base64.CorruptInputError`, see `error_wrapping`).
- Print the signature part as hex and say how many bytes it is (HS256 should be 32).
- Bonus: verify an HS256 signature with `crypto/hmac` + `crypto/sha256` and compare with `hmac.Equal`, not `==`.

## References

- encoding/base64 package: https://pkg.go.dev/encoding/base64
- Encoding.Strict: https://pkg.go.dev/encoding/base64#Encoding.Strict
- CorruptInputError: https://pkg.go.dev/encoding/base64#CorruptInputError
- encoding/hex package: https://pkg.go.dev/encoding/hex
- Go 1.22 release notes (AppendEncode/AppendDecode): https://go.dev/doc/go1.22
- RFC 4648 (Base16, Base32, Base64): https://www.rfc-editor.org/rfc/rfc4648
- RFC 7515 Appendix C (base64url without padding in JWS): https://www.rfc-editor.org/rfc/rfc7515#appendix-C
