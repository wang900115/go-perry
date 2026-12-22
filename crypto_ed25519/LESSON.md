# crypto/ed25519: Digital Signatures

> Go version used: `go1.27.5` (module declares `go 1.26.3`). `crypto/ed25519` is in the standard library since Go 1.13; `Options`, `VerifyWithOptions`, Ed25519ctx and Ed25519ph since Go 1.20. Since Go 1.26, `GenerateKey(nil)` always uses the secure random source (`GODEBUG=cryptocustomrand`).

## Why learn this

- **Signed tokens**: JWT/PASETO `EdDSA` / `v4.public` tokens are Ed25519. A service that only *verifies* tokens holds only the public key and can never mint one.
- **Webhooks and APIs that sign with a public key** (instead of a shared HMAC secret): every receiver can verify, only the sender can sign.
- **Software updates and release artifacts**: `signify`, `minisign`, Go's own checksum database (`sum.golang.org`) uses Ed25519 note signatures.
- **SSH keys** (`ssh-ed25519`), WireGuard-adjacent tooling, libp2p peer IDs.

Previous lessons: `crypto_hmac` = integrity with a **shared** secret; `crypto_aesgcm` = confidentiality + integrity with a shared key. Ed25519 = integrity + **authenticity** with a key pair: the private key signs, anyone with the public key verifies. It does not encrypt anything.

Docs: https://pkg.go.dev/crypto/ed25519 · https://pkg.go.dev/crypto#Signer · https://pkg.go.dev/crypto/x509#MarshalPKCS8PrivateKey · Spec: RFC 8032 (https://www.rfc-editor.org/rfc/rfc8032) · GODEBUG history: https://go.dev/doc/godebug

## Core concepts

### 1. Keys and sizes

| Constant | Bytes | Meaning |
| --- | --- | --- |
| `PublicKeySize` | 32 | encoded curve point A |
| `SeedSize` | 32 | random seed; RFC 8032 calls this "the private key" |
| `PrivateKeySize` | 64 | Go's `PrivateKey` = seed (32) followed by public key (32) |
| `SignatureSize` | 64 | R (32) and S (32) |

`PublicKey` and `PrivateKey` are just `[]byte` types. `priv.Seed()` returns the 32-byte seed; `NewKeyFromSeed(seed)` rebuilds the full key (and **panics** if the seed is not 32 bytes). Storing only the seed is enough.

`GenerateKey(nil)` uses a secure random source. If you pass a non-nil reader, it reads 32 bytes from it and is fully deterministic (useful for tests, dangerous with a bad reader).

### 2. How signing works (simplified)

1. `h = SHA-512(seed)`. The first half becomes the secret scalar `a` (with some bits "clamped"); `A = a*B` is the public key.
2. Nonce `r = SHA-512(second half of h || message)` mod L. **Derived, not random.**
3. `R = r*B`, `S = r + SHA-512(R || A || message) * a` mod L. Signature = `R || S`.
4. Verify checks `S*B == R + SHA-512(R || A || message) * A`.

Consequences:
- Signing is **deterministic**: same key + message gives the same signature. There is no per-signature RNG to get wrong (reusing the same ECDSA nonce for every signature leaked the PlayStation 3 signing key in 2010).
- The message is hashed twice (step 2 and 3), so Ed25519 needs the whole message in memory. That is why Ed25519ph (pre-hashed) exists.
- Go rejects a non-canonical S (`S >= L`), so you cannot create a second valid signature by adding L to S. Verification uses the cofactorless equation and compares the recomputed R bytes (see `crypto/internal/fips140/ed25519/ed25519.go` in your GOROOT). Other libraries (e.g. ZIP-215 consensus rules) may accept a slightly different set of edge-case signatures; this only matters for blockchain-style consensus.

### 3. API

```go
sig := ed25519.Sign(priv, msg)        // 64 bytes
ok  := ed25519.Verify(pub, msg, sig)  // bool
```

`PrivateKey` also implements `crypto.Signer`, so it plugs into `crypto/tls`, `crypto/x509.CreateCertificate`, `golang.org/x/crypto/ssh`:

```go
sig, err := priv.Sign(nil, msg, crypto.Hash(0)) // rand is ignored
```

`opts.HashFunc()` must be `crypto.Hash(0)` (plain Ed25519) or `crypto.SHA512` (Ed25519ph). Anything else is an error.

### 4. Variants via `*ed25519.Options` (Go 1.20)

- `Options{Context: "login-v1"}` -> **Ed25519ctx**: the context string (up to 255 bytes) is mixed into the signature. A signature for `login-v1` fails for `payment-v1` and for plain `Verify`. This is **domain separation**: one key, many purposes, no cross-protocol replay.
- `Options{Hash: crypto.SHA512}` -> **Ed25519ph**: you pass the 64-byte SHA-512 digest of the message (e.g. for a multi-GB file). Passing the raw message returns `bad Ed25519ph message hash length`.
- Verify with `VerifyWithOptions(pub, msg, sig, opts)`, which returns an `error` instead of a bool.

Note: Ed25519ctx and Ed25519ph are rarely used by other ecosystems (JWT, SSH, minisign all use plain Ed25519). Use them only when both sides are under your control.

### 5. Storing keys

- Private key: `x509.MarshalPKCS8PrivateKey(priv)` -> PEM type `PRIVATE KEY`. The DER is 48 bytes because it only stores the seed.
- Public key: `x509.MarshalPKIXPublicKey(pub)` -> PEM type `PUBLIC KEY` (44 bytes DER, the same format OpenSSL `openssl pkey -pubout` writes).
- `x509.ParsePKCS8PrivateKey` returns `any`; assert to the **value type** `ed25519.PrivateKey` (not `*ed25519.PrivateKey`).
- Keys support `Equal(crypto.PublicKey / crypto.PrivateKey)` (constant-time for private keys).

### 6. Signing a token correctly

- Sign the exact byte string that goes over the wire (here `kid.base64url(payload)`), and verify those same received bytes **before** parsing the payload.
- Include the key ID inside the signed part, and let the verifier look up the public key from its own trusted map. Never accept a public key sent inside the token.
- Check the signature length before calling `Verify` and treat every failure as the same opaque error.

## Full example

`main.go` in this directory (`go run .`). Sections:

1. Key sizes, `seed || public` layout, rebuilding from the seed.
2. RFC 8032 test vector 1 (empty message): public key and signature match the RFC.
3. Deterministic signatures.
4. Tampering: changed message, flipped signature bit, wrong public key, truncated signature.
5. `crypto.Signer` with `crypto.Hash(0)`, the rejected `crypto.SHA256`, and signing a digest by mistake.
6. Ed25519ctx and Ed25519ph with `Options`.
7. PKCS#8 / PKIX PEM round trip.
8. A small signed token with key IDs: forged payload, swapped key ID, unknown key ID.
9. `Verify` panicking on a 31-byte public key.

### Expected output

The public key in section 7 is derived from a fixed demo seed, so the whole output is deterministic.

```text
== 1. keys ==
public key bytes:  32 (PublicKeySize)
private key bytes: 64 (PrivateKeySize = seed || public key)
seed bytes:        32 (SeedSize, RFC 8032 calls this the private key)
priv[32:] == pub:  true
rebuilt from seed: true
signature bytes:   64

== 2. RFC 8032 test vector 1 ==
public key: d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a
signature:  e5564300c360ac729086e2cc806e828a...
matches RFC: true

== 3. deterministic signatures ==
same message, same signature: true
other message, other signature: true

== 4. tampering ==
original:         true
changed message:  false
flipped sig bit:  false
wrong public key: false
truncated sig:    false

== 5. crypto.Signer ==
Hash(0) (plain Ed25519): true
SHA256 opts: ed25519: expected opts.HashFunc() zero (unhashed message, for standard Ed25519) or SHA-512 (for Ed25519ph)
verify digest-signature against message: false

== 6. Options: ctx and ph ==
verify with ctx login-v1:   <nil>
verify with ctx payment-v1: ed25519: invalid signature
plain Verify:               false
ph verify digest:           <nil>
ph with raw message:        ed25519: bad Ed25519ph message hash length: 14

== 7. PEM (PKCS#8 / PKIX) ==
-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEAiojj3XQJ8ZX9UtstPLpdcspnCb8dlBIb83SIAbQPb1w=
-----END PUBLIC KEY-----
private DER bytes: 48 (only the 32-byte seed is stored)
parsed type: ed25519.PrivateKey ok: true equal: true
public equal: true

== 8. signed tokens with key IDs ==
token length: 129
valid: {"sub":"perry","role":"user"} <nil>
role changed: invalid token
kid swapped:  invalid token
unknown kid:  invalid token: unknown key id "k9"

== 9. wrong key length ==
recovered: ed25519: bad public key length: 31
```

## Common pitfalls

1. **Wrong lengths panic instead of returning errors.** `Verify`/`VerifyWithOptions` panic if the public key is not 32 bytes, `NewKeyFromSeed` panics if the seed is not 32 bytes, and `Sign` panics if the private key is not 64 bytes. When keys come from config, a database or the network, check `len(...)` first (or parse PEM through `crypto/x509`, which validates for you).
2. **Confusing the 32-byte seed with the 64-byte private key.** Other libraries (libsodium, RFC 8032, many JSON key formats) call the 32-byte seed the private key. Converting with `ed25519.PrivateKey(seed)` compiles but is wrong; use `NewKeyFromSeed(seed)`. Going the other way, export `priv.Seed()`, not `priv`.
3. **Signing something other than what you verify.** Pre-hashing and passing the digest with `crypto.Hash(0)` signs the digest bytes, not the message (section 5). Re-serializing JSON (key order, whitespace, number formats) before verifying gives different bytes and fails, or worse, tempts you to verify parsed data instead of raw bytes. Always sign and verify the exact transmitted bytes.

## Exercise

Build a small **signed release manifest** tool in one `main.go` (no answer provided):

1. Create a few in-memory "files" (`map[string][]byte`). Compute each file's SHA-256 and write a manifest in a fixed text format, one `hex(sha256)  name` line per file, sorted by name.
2. Sign the manifest with Ed25519ctx using context `"release-manifest-v1"`, and output the manifest plus a detached base64 signature.
3. Write a verifier that takes the manifest, signature, a PEM public key and the files, then:
   - rejects the whole release if the signature is invalid,
   - reports which files are missing, extra or have a mismatched hash.
4. Demonstrate: an untouched release passes; a modified file, a re-ordered manifest line and a signature verified with plain `ed25519.Verify` (no context) all fail.
5. Bonus: support key rotation, two trusted public keys identified by the first 8 hex chars of `sha256(publicKeyDER)` as the key ID.

## Suggested directory

`crypto_ed25519/`
