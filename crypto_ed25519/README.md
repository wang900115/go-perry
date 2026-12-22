# crypto_ed25519

Digital signatures with `crypto/ed25519`.

- Keys: `PublicKey` 32 bytes, `PrivateKey` 64 bytes (`seed || public key`), `Seed()` 32 bytes (what RFC 8032 calls the private key). Signatures are 64 bytes.
- `GenerateKey(nil)` uses a secure random source; `NewKeyFromSeed` is deterministic and panics on a wrong seed length.
- Signing is deterministic (no random nonce, unlike ECDSA): same key + message = same signature. The example checks RFC 8032 test vector 1.
- Any changed message byte, signature bit, wrong key or truncated signature makes `Verify` return `false`.
- `PrivateKey` implements `crypto.Signer`: pass `crypto.Hash(0)` for plain Ed25519; other hashes are rejected (only `crypto.SHA512` selects Ed25519ph).
- `Options{Context: ...}` (Ed25519ctx) separates domains: a signature made for `login-v1` does not verify for `payment-v1` or with plain `Verify`.
- Store keys as PKCS#8 / PKIX PEM with `crypto/x509`; parsing returns the value type `ed25519.PrivateKey`, not a pointer.
- Verify the exact bytes you received (never re-encode JSON first) and pick the public key by key ID on the verifier side.
- `Verify` **panics** if the public key is not 32 bytes: validate key length from untrusted input.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
