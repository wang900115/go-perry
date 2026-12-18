// Command encoding_xml demonstrates encoding/xml: struct tags, attributes,
// chardata/innerxml, nested paths, case-sensitive matching, silently ignored
// unknown elements, streaming with Decoder.Token, namespaces, custom
// TextMarshaler attributes, and charset handling.
package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// Book shows the most common struct tag options.
type Book struct {
	XMLName  xml.Name `xml:"book"`                // root element name
	ID       string   `xml:"id,attr"`             // attribute
	Lang     string   `xml:"lang,attr,omitempty"` // omitted when empty
	Title    string   `xml:"title"`               // child element
	Authors  []string `xml:"authors>author"`      // nested path, repeated element
	Price    float64  `xml:"price,omitempty"`
	Note     string   `xml:",comment"` // <!-- ... -->
	Internal string   `xml:"-"`        // never encoded
}

func section(title string) { fmt.Printf("\n== %s ==\n", title) }

func marshalBasics() {
	section("1. Marshal: attrs, nested paths, comments")
	b := Book{
		ID:       "b1",
		Title:    "Go & <XML>",
		Authors:  []string{"Ann", "Bob"},
		Note:     " reviewed ",
		Internal: "secret",
	}
	out, err := xml.MarshalIndent(b, "", "  ")
	if err != nil {
		panic(err)
	}
	// xml.Marshal never writes the <?xml ...?> declaration; prepend it yourself.
	fmt.Print(xml.Header)
	fmt.Println(string(out))
}

// Price uses ,chardata to keep both an attribute and text on one element.
type Price struct {
	Currency string `xml:"currency,attr"`
	Amount   string `xml:",chardata"`
}

type Product struct {
	XMLName xml.Name `xml:"product"`
	Name    string   `xml:"name"`
	Price   Price    `xml:"price"`
	Raw     struct {
		Inner string `xml:",innerxml"` // raw, unparsed XML inside <desc>
	} `xml:"desc"`
}

func chardataInnerXML() {
	section("2. ,chardata and ,innerxml")
	data := `<product><name>Pen</name><price currency="TWD">35</price>` +
		`<desc><b>blue</b> ink</desc></product>`
	var p Product
	if err := xml.Unmarshal([]byte(data), &p); err != nil {
		panic(err)
	}
	fmt.Printf("  name=%q price=%s %s\n", p.Name, p.Price.Amount, p.Price.Currency)
	fmt.Printf("  desc innerxml=%q\n", p.Raw.Inner)
}

type User struct {
	Name  string `xml:"name"`
	Email string `xml:"email"`
}

func caseAndUnknown() {
	section("3. Matching is case-sensitive; unknown elements are ignored")
	data := `<user><Name>Perry</Name><email>p@example.com</email><role>admin</role></user>`
	var u User
	err := xml.Unmarshal([]byte(data), &u)
	fmt.Printf("  err=%v name=%q email=%q\n", err, u.Name, u.Email)
	fmt.Println("  <Name> did not match `xml:\"name\"`, <role> was dropped silently")
}

type Item struct {
	SKU string `xml:"sku,attr"`
	Qty int    `xml:"qty"`
}

func streaming() {
	section("4. Streaming with Decoder.Token + DecodeElement")
	data := `<order id="42">
  <item sku="A"><qty>2</qty></item>
  <!-- gift -->
  <item sku="B"><qty>5</qty></item>
</order>`
	dec := xml.NewDecoder(strings.NewReader(data))
	total := 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			panic(err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "order" {
				fmt.Printf("  order attrs: %v=%v\n", t.Attr[0].Name.Local, t.Attr[0].Value)
			}
			if t.Name.Local == "item" {
				var it Item
				// DecodeElement consumes the whole <item> subtree.
				if err := dec.DecodeElement(&it, &t); err != nil {
					panic(err)
				}
				fmt.Printf("  item %s qty=%d\n", it.SKU, it.Qty)
				total += it.Qty
			}
		case xml.Comment:
			fmt.Printf("  comment: %q\n", strings.TrimSpace(string(t)))
		}
	}
	fmt.Println("  total qty:", total)
}

type Feed struct {
	XMLName xml.Name `xml:"http://www.w3.org/2005/Atom feed"`
	Title   string   `xml:"http://www.w3.org/2005/Atom title"`
}

func namespaces() {
	section("5. Namespaces: match by URI, not by prefix")
	withPrefix := `<a:feed xmlns:a="http://www.w3.org/2005/Atom"><a:title>News</a:title></a:feed>`
	var f Feed
	err := xml.Unmarshal([]byte(withPrefix), &f)
	fmt.Printf("  prefixed doc: err=%v title=%q space=%q\n", err, f.Title, f.XMLName.Space)

	wrongNS := `<feed xmlns="urn:other"><title>News</title></feed>`
	err = xml.Unmarshal([]byte(wrongNS), &f)
	fmt.Printf("  wrong namespace: %v\n", err)

	out, _ := xml.Marshal(Feed{Title: "News"})
	fmt.Printf("  marshal: %s\n", out)
}

// Level is encoded as a name in attributes via encoding.TextMarshaler.
type Level int

const (
	Low Level = iota + 1
	High
)

func (l Level) MarshalText() ([]byte, error) {
	switch l {
	case Low:
		return []byte("low"), nil
	case High:
		return []byte("high"), nil
	}
	return nil, fmt.Errorf("invalid level %d", int(l))
}

func (l *Level) UnmarshalText(b []byte) error {
	switch string(b) {
	case "low":
		*l = Low
	case "high":
		*l = High
	default:
		return fmt.Errorf("unknown level %q", b)
	}
	return nil
}

type Alert struct {
	XMLName xml.Name  `xml:"alert"`
	Level   Level     `xml:"level,attr"`
	At      time.Time `xml:"at"` // time.Time implements TextMarshaler (RFC 3339)
}

func textMarshaler() {
	section("6. TextMarshaler for attributes and time.Time")
	a := Alert{Level: High, At: time.Date(2026, 12, 18, 20, 0, 0, 0, time.UTC)}
	out, _ := xml.Marshal(a)
	fmt.Printf("  %s\n", out)

	var back Alert
	err := xml.Unmarshal(out, &back)
	fmt.Printf("  round trip: err=%v level=%d at=%s\n", err, back.Level, back.At.Format(time.RFC3339))

	err = xml.Unmarshal([]byte(`<alert level="urgent"><at>2026-12-18T20:00:00Z</at></alert>`), &back)
	fmt.Printf("  bad attr: %v\n", err)
}

func charsetAndErrors() {
	section("7. Charsets, strictness and syntax errors")
	big5 := `<?xml version="1.0" encoding="Big5"?><user><name>x</name></user>`
	var u User
	err := xml.Unmarshal([]byte(big5), &u)
	fmt.Printf("  Big5 without CharsetReader: %v\n", err)

	html := `<user><name>A &nbsp; B</name></user>`
	err = xml.Unmarshal([]byte(html), &u)
	fmt.Printf("  HTML entity (strict): %v\n", err)

	dec := xml.NewDecoder(strings.NewReader(html))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	err = dec.Decode(&u)
	fmt.Printf("  non-strict + HTMLEntity: err=%v name=%q\n", err, u.Name)

	err = xml.Unmarshal([]byte(`<user><name>x</user>`), &u)
	var se *xml.SyntaxError
	if errors.As(err, &se) {
		fmt.Printf("  syntax error at line %d: %s\n", se.Line, se.Msg)
	}
}

func encoderStream() {
	section("8. Encoder: write tokens and values incrementally")
	var buf bytes.Buffer
	enc := xml.NewEncoder(&buf)
	enc.Indent("", " ")
	start := xml.StartElement{Name: xml.Name{Local: "items"}}
	must(enc.EncodeToken(start))
	for i, sku := range []string{"A", "B"} {
		// Item has no XMLName field, so the element is named after the Go type: <Item>.
		must(enc.Encode(Item{SKU: sku, Qty: i + 1}))
	}
	must(enc.EncodeToken(start.End()))
	// Close flushes and reports unclosed tags; without it output may be missing.
	must(enc.Close())
	fmt.Println(buf.String())
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	marshalBasics()
	chardataInnerXML()
	caseAndUnknown()
	streaming()
	namespaces()
	textMarshaler()
	charsetAndErrors()
	encoderStream()
}
