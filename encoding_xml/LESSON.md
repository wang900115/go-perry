# encoding/xml: struct tags, streaming and the differences from JSON

## Why learn this

JSON won for new APIs, but XML is still everywhere in real systems: RSS/Atom feeds (see the `rss` topic), SOAP and banking/payment gateways, e-invoice formats, SAML assertions, Maven `pom.xml`, Office files (`.docx` is zipped XML), sitemaps, and many government data exports. `encoding/xml` looks like `encoding/json`, but it behaves differently in ways that produce silently empty fields rather than errors. Knowing the tag options and the streaming API lets you read large documents without loading them fully into memory.

## Core concepts

### Struct tags

| Tag | Meaning |
| --- | --- |
| `XMLName xml.Name \`xml:"book"\`` | Name of the element itself. Without it, Marshal uses the Go type name (`Item` -> `<Item>`). |
| `xml:"id,attr"` | Attribute on the element. |
| `xml:"title"` | Child element. |
| `xml:"authors>author"` | Nested path: `<authors><author>..</author></authors>`. |
| `xml:",chardata"` | Text content of this element (so an element can have attributes **and** text). |
| `xml:",innerxml"` | Raw, unparsed XML inside the element (Unmarshal) / written verbatim (Marshal). |
| `xml:",comment"` | An XML comment. |
| `xml:",any"` | Catches child elements no other field matched. |
| `xml:",omitempty"` / `xml:"-"` | Omit empty values / never encode the field. |
| `xml:"URI local"` | Name in a namespace (the URI, not the prefix). |

A slice field maps to a repeated element. `xml.Marshal` never writes the `<?xml ...?>` declaration; prepend `xml.Header` yourself.

### Unmarshal is forgiving (too forgiving)

- Element and attribute names are matched **case-sensitively** (`encoding/json` matches keys case-insensitively).
- Unknown elements and attributes are silently skipped; there is no `DisallowUnknownFields`.
- A missing element leaves the field at its zero value.

Together, a typo in a tag gives you an empty field and `err == nil`. Validate required fields after decoding.

### Streaming: `Decoder.Token` + `DecodeElement`

`xml.NewDecoder(r)` reads tokens from any `io.Reader`: `StartElement`, `EndElement`, `CharData`, `Comment`, `ProcInst`, `Directive`. A common pattern for large files is to loop on `Token()`, and when you see the `StartElement` you care about, call `dec.DecodeElement(&v, &start)` to decode that whole subtree into a struct, then continue. Memory stays proportional to one record, not the whole document. `Token()` also checks that start and end tags match and translates namespace prefixes into URIs (`RawToken` does neither). Note that `CharData`/`Comment` bytes returned by `Token` are only valid until the next call; use `tok = xml.CopyToken(tok)` to keep them.

### Namespaces

The decoder resolves prefixes, so `xml:"http://www.w3.org/2005/Atom title"` matches `<a:title>` when `a` is bound to that URI, and an element in a different namespace is rejected. On the encoding side, `encoding/xml` support for namespaces is limited: it repeats `xmlns="..."` on each element and has no good API to choose prefixes. If you must produce prefixed XML for a strict consumer (some SOAP services), you may need `,innerxml` or a template.

### Custom encoding

- `encoding.TextMarshaler` / `TextUnmarshaler` work for both attributes and character data (`time.Time` uses RFC 3339 this way). This is the easiest way to map an enum to names.
- `xml.Marshaler` / `xml.Unmarshaler` (`MarshalXML(e *Encoder, start StartElement)`, `UnmarshalXML(d *Decoder, start StartElement)`) give full control over an element; `MarshalerAttr` / `UnmarshalerAttr` do the same for attributes.

### Charsets and strictness

The decoder only understands UTF-8. Any declared `encoding="..."` other than UTF-8 (case-insensitive) fails, even `US-ASCII`, Big5, Shift_JIS or ISO-8859-1, unless you set `Decoder.CharsetReader`; the standard library has no converters, so you would use `golang.org/x/net/html/charset` or `golang.org/x/text`. By default the decoder is strict: HTML entities like `&nbsp;` are errors. `Strict = false`, `AutoClose` and `Entity = xml.HTMLEntity` relax this for HTML-ish input, but `encoding/xml` is not an HTML parser.

### Encoder

`xml.NewEncoder(w)` with `Indent`, `Encode(v)` and `EncodeToken(tok)` lets you write a large document incrementally. It buffers internally: call `Flush` (or `Close`, which also reports unclosed elements) before using the output.

### Security note

The decoder does not fetch external entities or DTDs, so classic XXE attacks do not apply. It still reads unbounded input, so wrap untrusted bodies with `io.LimitReader` or `http.MaxBytesReader`.

## Run

```bash
go run .
```

Expected output (Go 1.26.3):

```

== 1. Marshal: attrs, nested paths, comments ==
<?xml version="1.0" encoding="UTF-8"?>
<book id="b1">
  <title>Go &amp; &lt;XML&gt;</title>
  <authors>
    <author>Ann</author>
    <author>Bob</author>
  </authors>
  <!-- reviewed -->
</book>

== 2. ,chardata and ,innerxml ==
  name="Pen" price=35 TWD
  desc innerxml="<b>blue</b> ink"

== 3. Matching is case-sensitive; unknown elements are ignored ==
  err=<nil> name="" email="p@example.com"
  <Name> did not match `xml:"name"`, <role> was dropped silently

== 4. Streaming with Decoder.Token + DecodeElement ==
  order attrs: id=42
  item A qty=2
  comment: "gift"
  item B qty=5
  total qty: 7

== 5. Namespaces: match by URI, not by prefix ==
  prefixed doc: err=<nil> title="News" space="http://www.w3.org/2005/Atom"
  wrong namespace: expected element <feed> in name space http://www.w3.org/2005/Atom but have urn:other
  marshal: <feed xmlns="http://www.w3.org/2005/Atom"><title xmlns="http://www.w3.org/2005/Atom">News</title></feed>

== 6. TextMarshaler for attributes and time.Time ==
  <alert level="high"><at>2026-12-18T20:00:00Z</at></alert>
  round trip: err=<nil> level=2 at=2026-12-18T20:00:00Z
  bad attr: unknown level "urgent"

== 7. Charsets, strictness and syntax errors ==
  Big5 without CharsetReader: xml: encoding "Big5" declared but Decoder.CharsetReader is nil
  HTML entity (strict): XML syntax error on line 1: invalid character entity &nbsp;
  non-strict + HTMLEntity: err=<nil> name="A \u00a0 B"
  syntax error at line 1: element <name> closed by </user>

== 8. Encoder: write tokens and values incrementally ==
<items>
 <Item sku="A">
  <qty>1</qty>
 </Item>
 <Item sku="B">
  <qty>2</qty>
 </Item>
</items>
```

## Common pitfalls

1. **Typos and case mismatches give empty fields, not errors.** `xml:"name"` does not match `<Name>`, and unknown elements are dropped. Copy element names exactly from the schema or a sample, and check required fields after `Unmarshal`.
2. **Forgetting `XMLName` (or the root type) changes the output.** Without `XMLName`, `Marshal` names the element after the Go type (`<Item>`), and `Unmarshal` accepts any root element name. Add `XMLName` with the exact name to both pin the output and reject the wrong root.
3. **Loading huge files with `Unmarshal` / not flushing the `Encoder`.** `xml.Unmarshal` needs the whole document in memory; use `Decoder.Token` + `DecodeElement` for large exports. On the writing side, an `Encoder` that is never flushed or closed leaves output in its buffer.

## Exercise

Write a program that streams a sitemap file (`<urlset>` with many `<url><loc>..</loc><lastmod>..</lastmod><priority>..</priority></url>` entries, in the `http://www.sitemaps.org/schemas/sitemap/0.9` namespace) from stdin. Use `Decoder.Token` + `DecodeElement`, decode `lastmod` into `time.Time`, and print: the total number of URLs, the most recently modified URL, and every entry whose `loc` is not an absolute `https` URL (reuse what you learned in `net_url`). Then add a `-rewrite` flag that writes a new sitemap with an `Encoder` keeping only URLs modified in the last 30 days. Test it with a 100,000-entry generated file and make sure memory stays flat.

## References

- https://pkg.go.dev/encoding/xml
- https://pkg.go.dev/encoding/xml#Marshal (tag rules)
- https://pkg.go.dev/encoding/xml#Unmarshal (matching rules)
- https://pkg.go.dev/encoding/xml#Decoder
- https://pkg.go.dev/encoding#TextMarshaler
