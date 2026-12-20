# crypto/cipher: Authenticated Encryption with AES-GCM

> Go version used: `go1.26.3`. `crypto/aes`, `crypto/cipher.NewGCM` and `cipher.AEAD` exist since Go 1.2. `cipher.NewGCMWithRandomNonce` and the "`crypto/rand.Read` never returns an error" guarantee are Go 1.24.

## Why learn this

- **Encrypted cookies and session tokens**: store data on the client that it can neither read nor modify.
- **Encrypting fields at rest**: API keys, OAuth refresh tokens, personal data in a database column.
- **Envelope encryption**: cloud KMS hands you a data key; you encrypt the payload locally with AES-GCM.
- It is what TLS 1.2/1.3 uses for most connections (`TLS_AES_128_GCM_SHA256`, ...).

The previous topic `crypto_hmac` gives **integrity** (nobody changed this). AES-GCM is an **AEAD** (Authenticated Encryption with Associated Data): **confidentiality + integrity** in one primitive.

Docs: https://pkg.go.dev/crypto/cipher#AEAD · https://pkg.go.dev/crypto/cipher#NewGCM · https://pkg.go.dev/crypto/cipher#NewGCMWithRandomNonce · https://pkg.go.dev/crypto/aes · Spec: NIST SP 800-38D (https://csrc.nist.gov/pubs/sp/800/38/d/final)

## Core concepts

### 1. Block cipher + mode

`aes.NewCipher(key)` returns a `cipher.Block` that encrypts exactly one 16-byte block. The key length picks the variant: 16 bytes = AES-128, 24 = AES-192, 32 = AES-256. Any other length returns `aes.KeySizeError` ("crypto/aes: invalid key size 20").

A raw block is not usable on its own; a **mode** turns it into something that handles messages of any length. GCM = counter mode (CTR) for encryption + GHASH (a polynomial MAC over GF(2^128)) for the authentication tag.

```go
block, _ := aes.NewCipher(key) // key: 32 random bytes
aead, _ := cipher.NewGCM(block) // cipher.AEAD
aead.NonceSize() // 12
aead.Overhead()  // 16 (tag size)
```

On amd64 and arm64 Go uses hardware AES instructions (AES-NI / ARMv8 crypto) with constant-time assembly, so it is fast and safe against cache-timing attacks.

### 2. The `cipher.AEAD` interface

```go
Seal(dst, nonce, plaintext, additionalData []byte) []byte
Open(dst, nonce, ciphertext, additionalData []byte) ([]byte, error)
```

- `Seal` encrypts and **appends** `ciphertext || tag` to `dst` (same append convention as `hash.Sum(b)` and `strconv.AppendInt`).
- So `aead.Seal(nonce, nonce, pt, aad)` produces `nonce || ciphertext || tag` in one buffer: the most common storage format. The ciphertext is the same length as the plaintext; the total is `12 + len(pt) + 16`.
- `Open` recomputes the tag and compares it in constant time **before** decrypting. If anything is wrong it returns `nil` and the opaque error `cipher: message authentication failed`; you never get half-decrypted data.
- The docs say: "To reuse plaintext's storage for the encrypted output, use plaintext[:0] as dst. Otherwise, the remaining capacity of dst must not overlap plaintext." (and the same for Open with ciphertext).

### 3. The nonce: unique, not secret

The nonce ("number used once") does not need to be secret or unpredictable, but it **must never repeat for the same key**. It travels next to the ciphertext.

Why it is catastrophic to repeat: CTR mode computes `keystream = AES(key, nonce||counter)` and `ct = pt XOR keystream`. Two messages under the same key and nonce share a keystream, so `c1 XOR c2 = p1 XOR p2`. If the attacker knows or guesses one plaintext, they get the other without the key (the example does exactly that). Worse, a repeated nonce also leaks the GHASH authentication key, letting the attacker forge tags (the "forbidden attack").

Random 96-bit nonces are fine up to about 2^32 messages per key (NIST's limit for random nonces); beyond that, rotate the key.

### 4. Go 1.24 `NewGCMWithRandomNonce`

```go
aead, _ := cipher.NewGCMWithRandomNonce(block)
sealed := aead.Seal(nil, nil, pt, aad) // nonce generated and prepended
pt, err := aead.Open(nil, nil, sealed, aad)
```

`NonceSize()` is `0` (you pass `nil`), `Overhead()` is `28` (12 nonce + 16 tag). It removes the most common way to get GCM wrong. The block must come from `aes.NewCipher`.

### 5. Additional data (AAD)

The fourth argument is authenticated but **not encrypted** and **not stored** in the output. The decryptor must supply the same bytes. Use it to bind the ciphertext to its context:

- `"user=42"` for a per-user record: copying the encrypted blob into user 99's row makes `Open` fail.
- the cookie name, a table+column+primary key, a protocol version or key ID.

### 6. Keys

A key is 16/24/32 **uniformly random** bytes: generate with `crypto/rand.Read` (since Go 1.24 it never returns an error and crashes the program if the OS RNG fails), load from a secrets manager, or derive from a master key with HKDF (`crypto/hkdf`, Go 1.24). A human password is not a key: stretch it with a slow KDF such as `crypto/pbkdf2` (Go 1.24) or `golang.org/x/crypto/argon2`.

A `cipher.AEAD` from `NewGCM` holds no per-message state, so one instance can be shared across goroutines. (The `cipher.AEAD` docs do not state this explicitly; in practice the standard library GCM is stateless after construction and is widely used concurrently, e.g. by `crypto/tls`. I am not 100% sure this is a documented guarantee.)

## Complete example

`main.go` (run with `go run .`):

1. Valid and invalid key sizes.
2. `Seal`/`Open` with an explicit nonce and the `nonce||ct||tag` layout.
3. Tampering and truncation detected by `Open`.
4. AAD binding a record to a user.
5. Nonce reuse: identical ciphertexts and plaintext recovery by XOR, with no key.
6. Go 1.24 `NewGCMWithRandomNonce`.
7. A small `Box` helper that encrypts a cookie value to base64url with a context string as AAD.

Expected output (identical on every run: random keys and nonces are only shown as lengths and results; section 5 uses a fixed key and nonce):

```text
=== 1. Keys: AES-128/192/256 need exactly 16/24/32 bytes ===
key 16 bytes -> err=<nil>
key 20 bytes -> err=crypto/aes: invalid key size 20
key 32 bytes -> err=<nil>
random 32-byte key generated (AES-256)

=== 2. Seal/Open with an explicit nonce ===
NonceSize = 12 Overhead (tag) = 16
plaintext 19 bytes -> sealed 47 bytes (12 nonce + 19 ct + 16 tag)
Open -> "transfer 100 to bob", err=<nil>

=== 3. Tampering: flip one bit and Open fails ===
Open(tampered) -> out="", err=cipher: message authentication failed
Open(truncated) -> err = cipher: message authentication failed

=== 4. Additional data (AAD): authenticated, not encrypted ===
open with user=42 -> ok
open with user=99 -> error: cipher: message authentication failed (record cannot be moved to another user)

=== 5. Nonce reuse: same key + same nonce leaks plaintext ===
c1          = c8812876e4330cf53866fd2b0f0c4482
c1 again    = c8812876e4330cf53866fd2b0f0c4482 (identical: equality leaks)
attacker knows p1, recovers p2 = "retreat at noon!" (no key needed)

=== 6. Go 1.24 NewGCMWithRandomNonce: nonce handled for you ===
NonceSize = 0 Overhead = 28
len=33, two seals of the same text equal? false
Open -> "hello", err=<nil>

=== 7. Helper: encrypt a cookie value as base64url ===
token length = 56
decrypt -> "session=abc123", err=<nil>
wrong context -> box: cannot decrypt
bad base64 -> box: cannot decrypt: illegal base64 data at input byte 0
```

## Common pitfalls

1. **Reusing a nonce** (a counter that restarts at 0 after a process restart, a fixed nonce "for testing" that ships, two servers with the same key and their own counters). Use random nonces or `NewGCMWithRandomNonce`, and rotate keys long before 2^32 messages.
2. **Forgetting to store the nonce, or getting the slicing wrong.** `Seal(nil, nonce, ...)` returns only `ct||tag`; if you do not save the nonce you can never decrypt. When splitting, check `len(sealed) >= NonceSize()+Overhead()` first, otherwise slicing panics on short (attacker-supplied) input.
3. **Treating a password or a hex string as the key.** `[]byte("my-secret-password-32-bytes-long")` has 32 bytes but very little entropy; `hex.EncodeToString(key)` is 64 bytes and fails `NewCipher`. Decode or derive the key properly.
4. **Leaking why decryption failed.** Return one generic error (like `ErrDecrypt` in the example) for wrong key, tampering and wrong context, and never fall back to using unauthenticated data.

## Exercise

Build a **key-rotation-ready** box in a new file:

- The token format is `version(1 byte) || keyID(1 byte) || nonce || ciphertext || tag`, then base64url.
- The box holds a `map[byte]cipher.AEAD` of keys and a "current" key ID used for new encryptions; old keys can still decrypt.
- The version and key ID bytes must be covered by authentication (hint: think about what goes into AAD), so flipping the key ID byte must make decryption fail rather than select another key silently.
- Reject tokens shorter than the minimum length without panicking.
- Write a `_test.go` with cases: round trip, decrypt an old-key token after rotation, tampered key ID, truncated token, unknown key ID.

## Suggested directory

`crypto_aesgcm/`
