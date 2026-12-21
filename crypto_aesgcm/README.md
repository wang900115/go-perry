# crypto_aesgcm

Authenticated encryption with AES-GCM (`crypto/aes` + `crypto/cipher`).

- `aes.NewCipher` accepts only 16, 24 or 32-byte keys (AES-128/192/256); anything else is `aes.KeySizeError`.
- `cipher.NewGCM` returns a `cipher.AEAD`: `NonceSize()` 12, `Overhead()` 16 (the tag).
- `Seal(dst, nonce, plaintext, aad)` **appends** ciphertext+tag to `dst`; `Seal(nonce, nonce, pt, aad)` gives the usual `nonce||ciphertext||tag` layout.
- `Open` verifies the tag before returning anything: one flipped bit, truncation, wrong key or wrong AAD all give `cipher: message authentication failed`.
- Additional data (AAD) is authenticated but not encrypted: use it to bind a ciphertext to its context (user ID, record ID, cookie name).
- **Never reuse a nonce with the same key**: GCM is CTR mode underneath, so `c1 XOR c2 == p1 XOR p2` and authentication breaks too.
- Go 1.24 `cipher.NewGCMWithRandomNonce` generates and prepends a random nonce for you (`NonceSize()` 0, `Overhead()` 28). Limit: 2^32 messages per key.
- A key is random bytes, not a password: derive keys from passwords with a KDF (`crypto/pbkdf2`, `golang.org/x/crypto/argon2`).

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
