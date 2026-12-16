# crypto/hmac: Hashes, MACs and Webhook Signatures

> Go version used: `go1.26.3`. Everything here exists since early Go 1.x, except `strings.CutPrefix` (Go 1.20).

## Why learn this

- **Webhook verification**: payment providers, GitHub, chat platforms sign each request with HMAC-SHA256. Your handler must verify it before trusting the body.
- **Signed tokens and cookies**: JWT `HS256` (see the `jwt` topic) is exactly HMAC-SHA256 over `header.payload`.
- **Request signing between services**, signed download URLs, idempotency keys, cache keys and content checksums (plain hashes).

Docs: https://pkg.go.dev/crypto/hmac · https://pkg.go.dev/crypto/sha256 · https://pkg.go.dev/hash · HMAC spec: RFC 2104 (https://www.rfc-editor.org/rfc/rfc2104)

## Core concepts

### 1. Hash: fingerprint, no secret

```go
sum := sha256.Sum256(data)          // [32]byte (array, use sum[:] for a slice)
h := sha256.New()                   // hash.Hash for streaming
io.Copy(h, file)                    // hash.Hash is an io.Writer
digest := h.Sum(nil)                // []byte
```

`hash.Hash` documents that `Write` "never returns an error", so ignoring that error is fine. `Size()` is the digest length (32), `BlockSize()` the internal block (64).

Anyone can compute SHA-256, so a hash detects accidental corruption, not tampering: an attacker who changes the body just recomputes the hash.

### 2. `Sum(b)` appends, and does not reset

`Sum(b)` returns `append(b, digest...)`. It does **not** hash `b`. That is why the idiom is `Sum(nil)`. It also leaves the internal state untouched, so you can keep writing after `Sum`; call `Reset()` to start over.

### 3. HMAC: hash + secret key

```go
mac := hmac.New(sha256.New, key)  // the constructor, not sha256.New()
mac.Write(msg)
tag := mac.Sum(nil)
```

Internally HMAC computes `H((K ^ opad) || H((K ^ ipad) || msg))`. The key is padded/hashed to the block size, so any key length works, but use at least 32 random bytes (e.g. from `crypto/rand`).

Why not `sha256(key || msg)`? SHA-256 is a Merkle–Damgård hash: its output is its internal state. Knowing `sha256(key || msg)` and `len(key)`, an attacker can compute `sha256(key || msg || padding || extra)` without the key (length extension). HMAC's outer hash blocks this.

The result of `hmac.New` also implements `hash.Hash`, so `Reset`, `Size`, streaming with `io.Copy` all work.

### 4. Constant-time comparison

`hmac.Equal(a, b)` uses `crypto/subtle.ConstantTimeCompare`: its run time does not depend on where the first differing byte is. `==` on strings or `bytes.Equal` may return early, which in theory lets an attacker learn the correct MAC byte by byte from response timings.

Compare the **raw bytes**: decode hex/base64 first. Hex strings `"AB"` and `"ab"` are the same bytes but different strings.

### 5. Webhook pattern

1. Read the raw body bytes (do not re-encode parsed JSON: whitespace and key order change the bytes).
2. Parse the signature header (`sha256=<hex>`), decode the hex.
3. Check the timestamp is within a tolerance (replay protection).
4. Recompute `HMAC(secret, timestamp + "." + body)` and compare with `hmac.Equal`.
5. Only then parse and act on the body.

Signing the timestamp together with the body prevents an attacker from pairing an old valid signature with a fresh timestamp. The exact message format differs per provider; always follow their docs.

## Full example

See [main.go](main.go). Run it with `go run .`.

Expected output:

```text
== 1. sha256: one-shot vs streaming ==
Sum256("abc") = ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad
streamed      = ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad
Size/BlockSize = 32 64

== 2. Sum(b) APPENDS to b, it does not hash b ==
len(out)=35, starts with "ID:"
Sum does not reset state; Sum again = ba7816bf8f01cfea...
after Reset (empty input) = e3b0c44298fc1c14...

== 3. HMAC-SHA256 = hash + secret key ==
hex    = f7bc83f430538424b13298e6aa6fb143ef4d59a14946175997479dbc2d1a3cd8
base64 = 97yD9DBThCSxMpjmqm+xQ+9NWaFJRhdZl0edvC0aPNg=
other key  = 6c54a3f1708e3ed2...

== 4. Compare MACs with hmac.Equal (constant time) ==
hmac.Equal(tag, tag)     = true
hmac.Equal(tag, flipped) = false
hex strings, different case equal?  false
decode hex first, then compare:    true

== 5. Webhook verification ==
X-Timestamp: 1765600000
X-Signature: sha256=a56a2bc8a40b388c6a3aff0b3f8bd01660f1d467877368ddfb650336da7b90c7
valid           -> OK
tampered body   -> rejected: signature mismatch
replayed later  -> rejected: timestamp outside tolerance (10m0s old)
bad hex         -> rejected: malformed signature header: encoding/hex: invalid byte: U+007A 'z'
missing prefix  -> rejected: malformed signature header
```

`ba7816bf...` is the official SHA-256 test vector for `"abc"` (FIPS 180-2), and `f7bc83f4...` is the well-known HMAC-SHA256 value for key `"key"` and the "quick brown fox" message, so you can check the code against independent sources.

## Common pitfalls

1. **Comparing with `==` / `bytes.Equal`, or comparing encoded strings.** Use `hmac.Equal` on decoded bytes. Different hex case or base64 padding makes equal MACs look different.
2. **`h.Sum(buf)` with a non-empty `buf`, or forgetting `Reset`.** `Sum` appends, and reusing a hash without `Reset` hashes old data plus new data. Also, a `hash.Hash` is not safe for concurrent use: do not share one across goroutines.
3. **Verifying something other than the raw bytes.** Decoding JSON and re-marshalling before verifying changes the bytes and breaks valid signatures; verifying after acting on the body defeats the purpose. Also do not invent `sha256(secret + body)`: use HMAC.

## Exercise

Secret rotation: a provider lets you have two active secrets during rotation, and the header may carry several signatures: `X-Signature: sha256=<hex1>,sha256=<hex2>`.

Write `verifyAny(secrets [][]byte, ts, header string, body io.Reader, now time.Time) error` that:

- accepts the request if **any** signature matches **any** secret,
- streams the body into the HMAC (do not read it all into memory twice; hint: `io.TeeReader` or `io.MultiWriter`),
- still rejects stale timestamps and malformed entries,
- returns errors that callers can test with `errors.Is`.

Add a few test cases to `main` (valid with the old secret, valid with the new secret, both wrong).

## Suggested directory

`crypto_hmac`
