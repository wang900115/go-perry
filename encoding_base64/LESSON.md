# encoding/base64 and encoding/hex: Bytes as Text

> Go version used: `go1.26.3`. Everything in the example works on Go 1.22+ (`Encoding.AppendEncode` / `AppendDecode` were added in Go 1.22). No external services; runs the same on Windows, macOS and Linux.

## Why learn this

Binary data often has to travel through channels that only accept text:

- JWT / PASETO tokens (see `jwt`, `paseto`): each segment is **base64url without padding**
- `[]byte` fields in JSON (see `json_encoding`): `encoding/json` writes them as **standard base64 with padding**
- HTTP Basic auth headers, `data:` URLs, PEM certificates (see `cert`), email attachments (MIME)
- Hashes, IDs and keys printed in logs or configs, usually as **hex**

Picking the wrong variant is a classic "works in my test, fails in production" bug: a token decodes on one service and is rejected by another.

Docs: https://pkg.go.dev/encoding/base64 · https://pkg.go.dev/encoding/hex · RFC 4648: https://www.rfc-editor.org/rfc/rfc4648

## Core concepts

### 1. How base64 works

Every 3 input bytes (24 bits) are split into four 6-bit groups, and each group indexes a 64-character alphabet. Output is therefore `ceil(n/3)*4` characters with padding, i.e. about 33% larger. When the last group has 1 or 2 bytes, padding `=` fills the block to 4 characters (`==` or `=`). Raw encodings simply omit the `=`.

Hex is simpler: each byte becomes exactly 2 characters (`0-9a-f`), so output is 100% larger but trivially readable.

### 2. Four predefined encodings

| Encoding | Alphabet chars 62/63 | Padding | Typical use |
| --- | --- | --- | --- |
| `StdEncoding` | `+` `/` | `=` | JSON `[]byte`, MIME, PEM, Basic auth |
| `RawStdEncoding` | `+` `/` | none | some APIs / crypto formats |
| `URLEncoding` | `-` `_` | `=` | file names, URLs where `=` is fine |
| `RawURLEncoding` | `-` `_` | none | JWT, PASETO, URL query tokens |

`+` and `/` have special meaning in URLs and paths, which is why the URL-safe alphabet exists.
You can build others with `base64.NewEncoding(alphabet)`, `.WithPadding(base64.NoPadding)` and `.Strict()`.

### 3. How the decoder behaves

- An input byte outside the alphabet returns `base64.CorruptInputError`, an `int64` holding the **byte offset**: use `errors.As` to get it.
- **`'\r'` and `'\n'` are silently skipped** anywhere in the input (so MIME-wrapped base64 decodes directly). Spaces and tabs are **not** skipped.
- Padded encodings require correct padding; Raw encodings reject `=`.
- In base64 the last character can carry unused low bits. By default they are ignored, so `aGk=` and `aGl=` both decode to `"hi"`. **`Strict()`** requires those bits to be zero, giving one canonical text per byte slice (useful when the text is hashed or compared).

### 4. Buffer sizing and the append API

- `EncodedLen(n)` is exact. `DecodedLen(n)` is an **upper bound**: `Decode` returns `n`, and you must use `dst[:n]`.
- `EncodeToString` / `DecodeString` allocate; `AppendEncode` / `AppendDecode` (Go 1.22) append to an existing slice to avoid allocations in hot paths. `hex` has `AppendEncode` / `AppendDecode` too.

### 5. Streaming

`base64.NewEncoder(enc, w)` returns an `io.WriteCloser`. It can only emit full 4-character blocks, so it keeps up to 2 leftover bytes in memory. **`Close` flushes them and writes the padding**; it does not close `w`.
`base64.NewDecoder(enc, r)` returns an `io.Reader` and works with `io.Copy` (see `io_reader_writer`).
`hex.NewEncoder` / `hex.NewDecoder` exist too; `hex.Dumper` / `hex.Dump` produce `hexdump -C` style output for debugging.

### 6. hex errors

- Odd-length input returns `hex.ErrLength` (compare with `errors.Is`).
- A non-hex character returns `hex.InvalidByteError`.
- Decoding accepts both upper and lower case; encoding always writes lower case.

## Full example

`main.go` in this directory:

```go
// Package main demonstrates encoding/base64 and encoding/hex:
// alphabets, padding, error offsets, line breaks, strictness,
// streaming encoders, buffer sizing, and []byte in JSON.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

func main() {
	data := []byte{0xfb, 0xff, 0xfe, 'h', 'i'} // bytes chosen to hit '+' and '/'

	// 1. Four encodings = two alphabets x (padded | raw).
	fmt.Println("== 1. alphabets and padding ==")
	fmt.Printf("StdEncoding    %q\n", base64.StdEncoding.EncodeToString(data))
	fmt.Printf("RawStdEncoding %q\n", base64.RawStdEncoding.EncodeToString(data))
	fmt.Printf("URLEncoding    %q\n", base64.URLEncoding.EncodeToString(data))
	fmt.Printf("RawURLEncoding %q\n", base64.RawURLEncoding.EncodeToString(data))

	// 2. Decoding with the wrong variant fails with the byte offset.
	fmt.Println("\n== 2. wrong variant -> CorruptInputError ==")
	urlText := base64.RawURLEncoding.EncodeToString(data)
	_, err := base64.StdEncoding.DecodeString(urlText)
	var cie base64.CorruptInputError
	if errors.As(err, &cie) {
		fmt.Printf("Std decoding %q: %v (offset %d = %q)\n", urlText, err, int64(cie), urlText[cie])
	}
	_, err = base64.RawURLEncoding.DecodeString(urlText + "=")
	fmt.Println("Raw decoder given padding:", err)

	// 3. '\r' and '\n' are silently skipped; other whitespace is not.
	fmt.Println("\n== 3. line breaks are ignored ==")
	wrapped := "aGVsbG8s\r\nIGdvcGhl\ncg=="
	out, err := base64.StdEncoding.DecodeString(wrapped)
	fmt.Printf("%q -> %q err=%v\n", wrapped, out, err)
	_, err = base64.StdEncoding.DecodeString("aGVs bG8=")
	fmt.Println("with a space:", err)

	// 4. Non-canonical input: trailing bits must be zero only in Strict mode.
	fmt.Println("\n== 4. Strict ==")
	for _, s := range []string{"aGk=", "aGl="} { // both decode to "hi"
		lax, err1 := base64.StdEncoding.DecodeString(s)
		_, err2 := base64.StdEncoding.Strict().DecodeString(s)
		fmt.Printf("%s lax=%q err=%v | strict err=%v\n", s, lax, err1, err2)
	}

	// 5. DecodedLen is an upper bound: always slice with the returned n.
	fmt.Println("\n== 5. buffer sizing ==")
	src := []byte("aGk=")
	dst := make([]byte, base64.StdEncoding.DecodedLen(len(src)))
	n, _ := base64.StdEncoding.Decode(dst, src)
	fmt.Printf("EncodedLen(2)=%d DecodedLen(4)=%d n=%d dst=%q dst[:n]=%q\n",
		base64.StdEncoding.EncodedLen(2), len(dst), n, dst, dst[:n])
	buf := base64.RawURLEncoding.AppendEncode([]byte("token="), []byte("hi?"))
	fmt.Printf("AppendEncode -> %s\n", buf)

	// 6. Streaming: the encoder buffers up to 2 bytes until Close.
	fmt.Println("\n== 6. NewEncoder needs Close ==")
	var sb strings.Builder
	enc := base64.NewEncoder(base64.StdEncoding, &sb)
	io.WriteString(enc, "hello")
	fmt.Printf("before Close: %q\n", sb.String())
	enc.Close()
	fmt.Printf("after  Close: %q\n", sb.String())
	dec := base64.NewDecoder(base64.StdEncoding, strings.NewReader(sb.String()))
	plain, _ := io.ReadAll(dec)
	fmt.Printf("NewDecoder  : %q\n", plain)

	// 7. encoding/hex: 2 chars per byte, errors for odd length and bad chars.
	fmt.Println("\n== 7. hex ==")
	fmt.Println(hex.EncodeToString([]byte("Go!")))
	_, err = hex.DecodeString("abc")
	fmt.Println("odd length:", err, errors.Is(err, hex.ErrLength))
	_, err = hex.DecodeString("zz")
	fmt.Println("bad char  :", err)
	fmt.Print(hex.Dump([]byte("encoding/hex.Dump!")))

	// 8. encoding/json encodes []byte as padded standard base64.
	fmt.Println("\n== 8. []byte in JSON ==")
	type Msg struct {
		Sig []byte `json:"sig"`
	}
	j, _ := json.Marshal(Msg{Sig: data})
	fmt.Println(string(j))
	var m Msg
	err = json.Unmarshal([]byte(`{"sig":"-_-"}`), &m)
	fmt.Println("URL-safe text into []byte:", err)

	// Bonus: the same bytes compared after a round trip.
	back, _ := base64.URLEncoding.DecodeString(base64.URLEncoding.EncodeToString(data))
	fmt.Println("\nround trip equal:", bytes.Equal(back, data))
}
```

Run:

```bash
cd encoding_base64
go run .
```

Expected output:

```text
== 1. alphabets and padding ==
StdEncoding    "+//+aGk="
RawStdEncoding "+//+aGk"
URLEncoding    "-__-aGk="
RawURLEncoding "-__-aGk"

== 2. wrong variant -> CorruptInputError ==
Std decoding "-__-aGk": illegal base64 data at input byte 0 (offset 0 = '-')
Raw decoder given padding: illegal base64 data at input byte 7

== 3. line breaks are ignored ==
"aGVsbG8s\r\nIGdvcGhl\ncg==" -> "hello, gopher" err=<nil>
with a space: illegal base64 data at input byte 4

== 4. Strict ==
aGk= lax="hi" err=<nil> | strict err=<nil>
aGl= lax="hi" err=<nil> | strict err=illegal base64 data at input byte 3

== 5. buffer sizing ==
EncodedLen(2)=4 DecodedLen(4)=3 n=2 dst="hi\x00" dst[:n]="hi"
AppendEncode -> token=aGk_

== 6. NewEncoder needs Close ==
before Close: "aGVs"
after  Close: "aGVsbG8="
NewDecoder  : "hello"

== 7. hex ==
476f21
odd length: encoding/hex: odd length hex string true
bad char  : encoding/hex: invalid byte: U+007A 'z'
00000000  65 6e 63 6f 64 69 6e 67  2f 68 65 78 2e 44 75 6d  |encoding/hex.Dum|
00000010  70 21                                             |p!|

== 8. []byte in JSON ==
{"sig":"+//+aGk="}
URL-safe text into []byte: illegal base64 data at input byte 0

round trip equal: true
```

Points to notice:

- Section 1: the same 5 bytes produce `+//+` vs `-__-`, and the Raw variants drop the `=`.
- Section 2: the error says **where** decoding failed (offset 0, the `-`).
- Section 3: CRLF and LF inside the text disappear, but a space is an error.
- Section 4: `aGl=` is accepted by the default decoder and rejected by `Strict()`.
- Section 5: `DecodedLen` reserved 3 bytes but only 2 were written; `dst` still has a trailing `\x00`.
- Section 6: before `Close` only the first full block `aGVs` was written.
- Section 8: a URL-safe token cannot be put directly into a `[]byte` JSON field.

## Common pitfalls

1. **Mixing variants.** JWT segments are `RawURLEncoding`; decoding them with `StdEncoding` fails on `-`/`_` or on the missing `=`. Worse, short inputs that happen to contain neither `-`, `_` nor need padding decode fine, so tests with small data may pass. Decide the variant from the spec, not from trial and error.
2. **Using the whole `DecodedLen` buffer.** `dst := make([]byte, DecodedLen(len(src)))` followed by using `dst` instead of `dst[:n]` leaks zero bytes into your data (and into hashes or signature checks).
3. **Forgetting `Close` on `NewEncoder`.** Without it the last 1-2 bytes and the padding are never written; the output looks almost right and fails to decode or decodes truncated. `defer enc.Close()` is not enough if you read the destination before the function returns.

Also worth knowing: base64 is **encoding, not encryption**. Anyone can decode it. For secrets, generate random bytes with `crypto/rand` and then encode them (or use `crypto/rand.Text`, see `math_rand_v2`).

## Exercise

Write a small CLI `b64` that reads stdin and writes stdout:

- Flags (use `flag`, see `flag_cli`): `-d` decode instead of encode, `-url` use the URL-safe alphabet, `-raw` no padding, `-wrap N` wrap encoded output every N characters (0 = no wrapping), `-strict`.
- Stream with `base64.NewEncoder` / `NewDecoder` and `io.Copy`; do not read the whole input into memory.
- For `-wrap`, write a custom `io.Writer` that inserts `\n` every N bytes and place it between the encoder and `os.Stdout`.
- Make sure `b64 -wrap 76 < file | b64 -d` reproduces the original file byte for byte (hint: which characters does the decoder skip?).
- On a decode error, print the byte offset from `CorruptInputError` and exit with code 1.
- Bonus: add `-hex` to switch to `encoding/hex`, and check what your wrapping writer does to hex decoding.

## Suggested directory name

`encoding_base64`
