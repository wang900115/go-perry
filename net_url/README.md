# net_url

Parsing, escaping and building URLs with `net/url`.

- `url.Parse` splits a URL into `Scheme`, `User`, `Host` (`Hostname()`/`Port()`), `Path`, `RawQuery` and `Fragment`; `Redacted()` hides passwords for logs.
- `Query()` returns a **fresh copy** of `url.Values` (`map[string][]string`); write it back with `u.RawQuery = q.Encode()` (keys sorted).
- `PathEscape` vs `QueryEscape`: spaces become `%20` vs `+`, and `+` means a space only in queries.
- Build URLs with `url.URL{}`, `JoinPath` and `url.Values`, never with `fmt.Sprintf`.
- `ResolveReference` resolves relative links the way a browser does (RFC 3986).
- `Parse` is lenient: `localhost:8080/x` has scheme `localhost`, `example.com/x` is only a path. Check `Scheme` and `Host` yourself.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
