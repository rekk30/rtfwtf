package rtfwtf

import (
	"strings"
	"testing"
)

// benchDoc builds an RTF document of roughly target bytes that exercises
// paragraphs, inline styles, lists, tables, links, footnotes and one image.
func benchDoc(target int) []byte {
	var sb strings.Builder
	sb.Grow(target + 4096)
	sb.WriteString(`{\rtf1\ansi{\fonttbl{\f0 Arial;}{\f1 Times New Roman;}}{\colortbl;\red255\green0\blue0;\red0\green0\blue255;}`)
	for sb.Len() < target {
		sb.WriteString(`\pard\f0\fs20 The quick brown fox {\b jumps} over {\i the lazy} dog {\cf1 every} morning.\par`)
		sb.WriteString(`\pard{\field{\*\fldinst HYPERLINK "https://example.com/page"}{\fldrslt a link}}\par`)
		sb.WriteString(`\pard\ls1\ilvl0 first item\par\pard\ls1\ilvl0 second item\par\pard\ls1\ilvl1 nested item\par`)
		sb.WriteString(`\trowd\trhdr\cellx1000\cellx3000\intbl Name\cell Value\cell\row`)
		sb.WriteString(`\trowd\cellx1000\cellx3000\intbl alpha\cell 1\cell\row\pard\par`)
		sb.WriteString(`\pard Text with a footnote{\footnote a note} and more text.\par`)
		sb.WriteString(`\pard{\pict\pngblip\picw1\pich1\picwgoal15\pichgoal15 89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c4890000000d4944415478da63f8cf00000003000100c6c7b5b90000000049454e44ae426082}\par`)
	}
	sb.WriteString(`}`)
	return []byte(sb.String())
}

func benchConverter(b *testing.B, format Format, doc []byte) {
	b.Helper()
	c, err := New(WithFormat(format))
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(doc)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := c.FromBytes(doc); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHTML1MB(b *testing.B)       { benchConverter(b, FormatHTML, benchDoc(1<<20)) }
func BenchmarkMarkdown1MB(b *testing.B)   { benchConverter(b, FormatMarkdown, benchDoc(1<<20)) }
func BenchmarkHTMLSmall(b *testing.B)     { benchConverter(b, FormatHTML, benchDoc(4<<10)) }
func BenchmarkMarkdownSmall(b *testing.B) { benchConverter(b, FormatMarkdown, benchDoc(4<<10)) }

func BenchmarkHTMLPlainText(b *testing.B) {
	var sb strings.Builder
	for sb.Len() < 1<<20 {
		sb.WriteString(`\pard A plain paragraph with no formatting at all, just words.\par`)
	}
	doc := []byte(`{\rtf1\ansi ` + sb.String() + `}`)
	benchConverter(b, FormatHTML, doc)
}

func BenchmarkMarkdownPlainText(b *testing.B) {
	var sb strings.Builder
	for sb.Len() < 1<<20 {
		sb.WriteString(`\pard A plain paragraph with no formatting at all, just words.\par`)
	}
	doc := []byte(`{\rtf1\ansi ` + sb.String() + `}`)
	benchConverter(b, FormatMarkdown, doc)
}

func BenchmarkHTMLMarkdown1MB(b *testing.B) {
	c, err := New(WithFormats(FormatHTML, FormatMarkdown))
	if err != nil {
		b.Fatal(err)
	}
	doc := benchDoc(1 << 20)
	b.SetBytes(int64(len(doc)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := c.ConvertBytes(doc); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHTMLMarkdownPlainText(b *testing.B) {
	var sb strings.Builder
	for sb.Len() < 1<<20 {
		sb.WriteString(`\pard A plain paragraph with no formatting at all, just words.\par`)
	}
	doc := []byte(`{\rtf1\ansi ` + sb.String() + `}`)
	c, err := New(WithFormats(FormatHTML, FormatMarkdown))
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(doc)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := c.ConvertBytes(doc); err != nil {
			b.Fatal(err)
		}
	}
}
