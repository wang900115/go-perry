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
