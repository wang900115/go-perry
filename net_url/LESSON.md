# net/url: Parsing, Escaping and Building URLs

> Go version used: `go1.26.3`. Everything in the example works on Go 1.19+ (`URL.JoinPath` was added in Go 1.19, `Values.Has` in Go 1.17, `URL.Redacted` in Go 1.15).

## Why learn this

URLs show up everywhere in back-end code:

- Building requests to third-party APIs (query parameters, path IDs with special characters)
- Reading query strings in handlers (`r.URL.Query()` in `net/http`, see `http_servemux`)
- Validating user-supplied links (webhooks, redirect targets, avatars)
- Crawlers and proxies that must turn relative links into absolute ones
- Logging connection strings without leaking passwords

String concatenation (`"...?q=" + input`) breaks as soon as the input contains `&`, `#`, `/`, a space or non-ASCII text, and can even let a user inject extra parameters.

Docs: https://pkg.go.dev/net/url · RFC 3986: https://www.rfc-editor.org/rfc/rfc3986

## Core concepts

### 1. The `url.URL` struct

```
https://alice:s3cret@api.example.com:8443/v1/users/42?sort=name&tag=a#top
└─┬─┘   └────┬─────┘ └────────┬─────────┘└────┬─────┘ └──────┬──────┘ └┬┘
Scheme      User             Host            Path         RawQuery  Fragment
```

- `Host` keeps the port; use `Hostname()` and `Port()` to split it (they handle IPv6 brackets like `[::1]:9000`).
- `Path` is stored **decoded**. `RawPath` is only set when the original encoding cannot be recovered from `Path` (for example an encoded `%2F`). Use `EscapedPath()` to get the wire form instead of reading `RawPath` directly.
- `RawQuery` is stored **encoded** and is not parsed until you call `Query()`.
- `String()` reassembles the URL, escaping each part with the right rules. `Redacted()` is the same but replaces the password with `xxxxx`.

### 2. `url.Values`

`url.Values` is just `map[string][]string`, because a key may repeat (`tag=a&tag=b`).

- `Get` returns the **first** value or `""`; use `Has` (or the map directly) to tell "missing" from "empty".
- `Set` replaces, `Add` appends, `Del` removes.
- `u.Query()` parses `RawQuery` **every time and returns a new map**. Changing it does not change `u`; assign `u.RawQuery = q.Encode()` to write it back.
- `Encode()` sorts keys, so output is deterministic (handy for signatures and cache keys), but the original order is lost.
- Malformed pairs are silently dropped by `Query()`; use `url.ParseQuery` if you need the error.
- Since Go 1.17, `;` is no longer a separator and `ParseQuery("a=1;b=2&c=3")` returns `map[c:[3]]` together with an `invalid semicolon separator in query` error, and `Query()` silently drops that pair (see the Go 1.17 release notes: https://go.dev/doc/go1.17#semicolons).

### 3. Two escaping rules

| | `PathEscape` | `QueryEscape` |
| --- | --- | --- |
| space | `%20` | `+` |
| `/` | `%2F` | `%2F` |
| `&`, `=`, `+` | kept | escaped |
| use for | one path segment | one query key or value |

The decoder side matters too: `QueryUnescape("a+b")` is `"a b"`, but `PathUnescape("a+b")` is `"a+b"`. A `+` means "space" only inside a query string (a legacy of HTML form encoding).
Internally both call the same `escape` function with a different "mode" (`encodePathSegment`, `encodeQueryComponent`, ...) that decides which bytes must be percent-encoded.

### 4. Build with fields, not `fmt.Sprintf`

Fill a `url.URL`, use `JoinPath` for path segments and `url.Values{...}.Encode()` for the query, then call `String()`. Each part is escaped by its own rules.
Note that `JoinPath` treats `/` inside an element as a separator, so `JoinPath("search", "Tom & Jerry/2")` produces **three** segments. If a value must stay one segment, escape it with `PathEscape` and set both `Path` and `RawPath` yourself, or (simpler) move it to the query.

### 5. `ResolveReference`

`base.ResolveReference(ref)` implements RFC 3986 section 5.2: `setup.html`, `../api/`, `/root`, `?page=2` and `//cdn.example.com/x.js` are resolved against the base like a browser would, and `.`/`..` segments are removed.

### 6. `Parse` is lenient

`url.Parse` almost never fails; it accepts relative references, so many "wrong" inputs parse successfully:

- `localhost:8080/health` → `Scheme="localhost"`, `Opaque="8080/health"`, no host.
- `example.com/path` → only a `Path`, no host.
- Errors (a `*url.Error` with `Op`, `URL`, `Err`) mostly come from invalid characters, bad escapes like `%zz`, or bad ports.
- `url.ParseRequestURI` is stricter (it requires an absolute URI or an absolute path and rejects `example.com/path`; it assumes there is no fragment, so a `#` stays inside `Path`), but it still does not check the scheme or host for you.

## Full example

`main.go` (run with `go run .`):

```go
// Command net_url demonstrates how net/url parses, escapes and builds URLs.
package main

import (
	"errors"
	"fmt"
	"net/url"
)

func section(title string) { fmt.Printf("\n== %s ==\n", title) }

func main() {
	// 1. Anatomy of a URL.
	section("1. Parse into fields")
	u, err := url.Parse("https://alice:s3cret@api.example.com:8443/v1/users/42?sort=name&tag=a&tag=b#top")
	if err != nil {
		panic(err)
	}
	fmt.Println("Scheme:  ", u.Scheme)
	fmt.Println("User:    ", u.User.Username())
	fmt.Println("Host:    ", u.Host, "| Hostname:", u.Hostname(), "| Port:", u.Port())
	fmt.Println("Path:    ", u.Path)
	fmt.Println("RawQuery:", u.RawQuery)
	fmt.Println("Fragment:", u.Fragment)
	fmt.Println("Redacted:", u.Redacted())

	// 2. Query values are a map[string][]string.
	section("2. Query values")
	q := u.Query() // parses RawQuery into a fresh copy every call
	fmt.Println("Get(tag):   ", q.Get("tag"))
	fmt.Println("q[\"tag\"]:   ", q["tag"])
	fmt.Println("Has(limit): ", q.Has("limit"), "| Get(limit):", fmt.Sprintf("%q", q.Get("limit")))
	q.Set("limit", "10")
	q.Add("tag", "c & d")
	q.Del("sort")
	fmt.Println("u.RawQuery unchanged:", u.RawQuery)
	u.RawQuery = q.Encode() // keys are sorted by Encode
	fmt.Println("after Encode:        ", u.RawQuery)

	// 3. Path escaping vs query escaping.
	section("3. PathEscape vs QueryEscape")
	s := "a b/c?d&e=f+g"
	fmt.Println("PathEscape: ", url.PathEscape(s))
	fmt.Println("QueryEscape:", url.QueryEscape(s))
	plus, _ := url.QueryUnescape("a+b")
	pathPlus, _ := url.PathUnescape("a+b")
	fmt.Printf("QueryUnescape(a+b)=%q PathUnescape(a+b)=%q\n", plus, pathPlus)

	// 4. Building URLs safely.
	section("4. Build with fields, not fmt.Sprintf")
	name := "Tom & Jerry/2"
	bad := fmt.Sprintf("https://example.com/search/%s?q=%s", name, name)
	fmt.Println("Sprintf:", bad)
	b := &url.URL{Scheme: "https", Host: "example.com"}
	b = b.JoinPath("search", name)
	b.RawQuery = url.Values{"q": {name}}.Encode()
	fmt.Println("URL{}:  ", b.String())
	fmt.Println("Path:   ", b.Path, "| EscapedPath:", b.EscapedPath())

	// 5. Resolving relative references (like a browser following a link).
	section("5. ResolveReference")
	base, _ := url.Parse("https://example.com/docs/guide/intro.html")
	for _, ref := range []string{"setup.html", "../api/", "/root", "?page=2", "//cdn.example.com/x.js"} {
		r, _ := url.Parse(ref)
		fmt.Printf("%-24s -> %s\n", ref, base.ResolveReference(r))
	}

	// 6. Pitfall: Parse is very lenient.
	section("6. Lenient parsing pitfalls")
	for _, raw := range []string{"localhost:8080/health", "example.com/path", "/just/a/path", "http://[::1]:9000/"} {
		p, err := url.Parse(raw)
		if err != nil {
			fmt.Printf("%-22s error: %v\n", raw, err)
			continue
		}
		fmt.Printf("%-22s Scheme=%q Host=%q Path=%q Opaque=%q\n", raw, p.Scheme, p.Host, p.Path, p.Opaque)
	}
	_, err = url.Parse("http://exa mple.com/")
	var ue *url.Error
	fmt.Println("space in host -> *url.Error:", errors.As(err, &ue), "| Op:", ue.Op, "| Err:", ue.Err)
	_, err = url.ParseRequestURI("example.com/path")
	fmt.Println("ParseRequestURI(example.com/path):", err)

	// 7. Validating user input as an absolute http(s) URL.
	section("7. Validate an absolute http(s) URL")
	for _, in := range []string{"https://go.dev/doc", "go.dev/doc", "javascript:alert(1)", "http:///nohost"} {
		fmt.Printf("%-22s valid=%v\n", in, isHTTPURL(in))
	}
}

// isHTTPURL reports whether s is an absolute http or https URL with a host.
func isHTTPURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
```

Expected output:

```text

== 1. Parse into fields ==
Scheme:   https
User:     alice
Host:     api.example.com:8443 | Hostname: api.example.com | Port: 8443
Path:     /v1/users/42
RawQuery: sort=name&tag=a&tag=b
Fragment: top
Redacted: https://alice:xxxxx@api.example.com:8443/v1/users/42?sort=name&tag=a&tag=b#top

== 2. Query values ==
Get(tag):    a
q["tag"]:    [a b]
Has(limit):  false | Get(limit): ""
u.RawQuery unchanged: sort=name&tag=a&tag=b
after Encode:         limit=10&tag=a&tag=b&tag=c+%26+d

== 3. PathEscape vs QueryEscape ==
PathEscape:  a%20b%2Fc%3Fd&e=f+g
QueryEscape: a+b%2Fc%3Fd%26e%3Df%2Bg
QueryUnescape(a+b)="a b" PathUnescape(a+b)="a+b"

== 4. Build with fields, not fmt.Sprintf ==
Sprintf: https://example.com/search/Tom & Jerry/2?q=Tom & Jerry/2
URL{}:   https://example.com/search/Tom%20&%20Jerry/2?q=Tom+%26+Jerry%2F2
Path:    search/Tom & Jerry/2 | EscapedPath: search/Tom%20&%20Jerry/2

== 5. ResolveReference ==
setup.html               -> https://example.com/docs/guide/setup.html
../api/                  -> https://example.com/docs/api/
/root                    -> https://example.com/root
?page=2                  -> https://example.com/docs/guide/intro.html?page=2
//cdn.example.com/x.js   -> https://cdn.example.com/x.js

== 6. Lenient parsing pitfalls ==
localhost:8080/health  Scheme="localhost" Host="" Path="" Opaque="8080/health"
example.com/path       Scheme="" Host="" Path="example.com/path" Opaque=""
/just/a/path           Scheme="" Host="" Path="/just/a/path" Opaque=""
http://[::1]:9000/     Scheme="http" Host="[::1]:9000" Path="/" Opaque=""
space in host -> *url.Error: true | Op: parse | Err: invalid character " " in host name
ParseRequestURI(example.com/path): parse "example.com/path": invalid URI for request

== 7. Validate an absolute http(s) URL ==
https://go.dev/doc     valid=true
go.dev/doc             valid=false
javascript:alert(1)    valid=false
http:///nohost         valid=false
```

## Common pitfalls

1. **Editing `u.Query()` and expecting `u` to change.** `Query()` returns a new map each call. Always finish with `u.RawQuery = q.Encode()`. In a loop, call `Query()` once, not on every iteration.
2. **Using the wrong escape function.** `QueryEscape` in a path turns spaces into `+`, which a server decodes as a literal `+`. `PathEscape` in a query leaves `&` and `=` unescaped, so `Tom&admin=1` becomes an extra parameter. Use `url.Values` and `JoinPath` and let the package choose.
3. **Trusting `url.Parse` as a validator.** `err == nil` does not mean "this is a web URL": `javascript:alert(1)`, `example.com/x` and `http:///nohost` all parse. Check `Scheme` against an allow-list and require a non-empty `Host` (see `isHTTPURL`). For redirect targets, also compare `Hostname()` against the hosts you trust to avoid open redirects.

## Exercise

Write `func SignedURL(base string, params map[string]string, secret string) (string, error)` that:

1. Parses `base` and rejects it unless the scheme is `https` and the host is non-empty.
2. Merges `params` into any query that `base` already has (existing keys are replaced, repeated keys in `base` are kept otherwise).
3. Adds `ts=<unix seconds>` and then `sig=<hex HMAC-SHA256 of the encoded query without sig>` using `crypto/hmac`.
4. Returns the final URL string.

Then write `func VerifySignedURL(raw, secret string, maxAge time.Duration) error` that recomputes the signature and rejects expired or tampered URLs. Test it with a value containing `&`, `=`, `+`, a space and Chinese characters. Think about why the sorted output of `Values.Encode()` makes the signature stable.

## References

- `net/url` package: https://pkg.go.dev/net/url
- `URL.JoinPath`: https://pkg.go.dev/net/url#URL.JoinPath
- `URL.ResolveReference`: https://pkg.go.dev/net/url#URL.ResolveReference
- Go 1.17 query semicolon change: https://go.dev/doc/go1.17#semicolons
- RFC 3986: https://www.rfc-editor.org/rfc/rfc3986
