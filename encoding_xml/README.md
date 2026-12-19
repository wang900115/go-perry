# encoding_xml

XML with `encoding/xml`.

- Struct tags: `XMLName`, `,attr`, `a>b` nested paths, `,chardata`, `,innerxml`, `,comment`, `,omitempty`, `-`; `xml.Header` is not added by `Marshal`.
- Unmarshal matches names case-sensitively and silently ignores unknown elements: a tag typo is an empty field, not an error.
- Stream large documents with `Decoder.Token` + `DecodeElement`; write incrementally with `Encoder` and `Close`.
- Namespaces match by URI, not prefix; marshalling repeats `xmlns`.
- `encoding.TextMarshaler` for enum attributes and `time.Time`.
- Non-UTF-8 charsets need `CharsetReader`; HTML entities need `Strict = false` + `xml.HTMLEntity`; `*xml.SyntaxError` carries the line.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
