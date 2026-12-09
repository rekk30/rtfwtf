package rtfwtf

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/rekk30/rtfwtf/internal/render"
)

func TestFieldInstrInvalidUTF8NoPanic(t *testing.T) {
	// Regression: strings.ToUpper changed the byte length of invalid UTF-8 and
	// the derived index sliced past the end of the instruction.
	in := []byte(`\field{\fldinst` + "\xb0" + `HYPERLINK{\fldrslt`)
	out, err := FromBytes(in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "<a ") {
		t.Fatalf("unexpected link: %q", out)
	}
}

func TestInvalidUTF8TextDecoded(t *testing.T) {
	got := must(t, "{\\rtf1\\ansi a\xffb}")
	if want := "<p>a\u00ffb</p>"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestRenderKeyOptions(t *testing.T) {
	base, err := New()
	if err != nil {
		t.Fatal(err)
	}
	strict, err := New(WithStrict(true))
	if err != nil {
		t.Fatal(err)
	}
	keep, err := New(WithKeepUnsupportedImages(true))
	if err != nil {
		t.Fatal(err)
	}
	handler, err := New(WithImageHandler(func(context.Context, Image) (string, error) { return "u", nil }))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]*Converter{"strict": strict, "keep": keep, "handler": handler} {
		if c.key == base.key {
			t.Fatalf("%s does not change the render key", name)
		}
	}
}

func TestListTypeSwitchExact(t *testing.T) {
	got := must(t, `{\rtf1\ansi\pard\ls1\ilvl0\pnlvlblt one\par\pard\ls1\ilvl0\pnlvlbody two\par}`)
	want := `<ul><li>one</li></ul><ol><li>two</li></ol>`
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFieldWithoutResultExact(t *testing.T) {
	got := must(t, `{\rtf1\ansi{\field{\*\fldinst HYPERLINK "https://example.com"}{}}}`)
	if got != "" {
		t.Fatalf("got %q want empty", got)
	}
}

func TestConcurrentOutputIdentical(t *testing.T) {
	c, err := New(WithFormat(FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	in := []byte(`{\rtf1\ansi{\b Bold} and {\i italic}\par\trowd\trhdr\cellx1000\intbl A\cell\row\pard\par}`)
	want, err := c.FromBytes(in)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan string, 64)
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := c.FromBytes(in)
			if err != nil {
				errs <- err.Error()
				return
			}
			if got != want {
				errs <- "output mismatch"
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
}

func TestImageFormatsEndToEnd(t *testing.T) {
	dib := make([]byte, 40+8+4)
	dib[0] = 40
	dib[4] = 1
	dib[8] = 1
	dib[12] = 1
	dib[14] = 8
	dib[20] = 4
	dib[32] = 2
	cases := []struct{ name, in, prefix string }{
		{"dib", `{\rtf1\ansi{\pict\dibitmap\picw1\pich1 ` + hex.EncodeToString(dib) + `}}`, "data:image/bmp;base64,"},
		{"jpeg", `{\rtf1\ansi{\pict\jpegblip\picw1\pich1 ffd8ffe0}}`, "data:image/jpeg;base64,"},
		{"png sniffed", `{\rtf1\ansi{\pict\picw1\pich1 89504e470d0a1a0a}}`, "data:image/png;base64,"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := must(t, tc.in)
			if !strings.Contains(got, tc.prefix) {
				t.Fatalf("got %q want prefix %q", got, tc.prefix)
			}
		})
	}
	c, err := New(WithKeepUnsupportedImages(true))
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.FromBytes([]byte(`{\rtf1\ansi{\pict\emfblip\picw1\pich1 00ff}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "data:image/emf;base64,") {
		t.Fatalf("got %q", got)
	}
}

func TestTableCellLineBreak(t *testing.T) {
	in := `{\rtf1\ansi\trowd\trhdr\cellx1000\intbl A\line B\cell\row\pard\par}`
	if got, want := must(t, in), `<table><tr><th width="66">A<br>B</th></tr></table>`; got != want {
		t.Fatalf("html got %q want %q", got, want)
	}
	if got, want := mustMarkdown(t, in), "| A<br>B |\n| --- |\n"; got != want {
		t.Fatalf("markdown got %q want %q", got, want)
	}
}

func TestTableCellLinkMarkdown(t *testing.T) {
	in := `{\rtf1\ansi\trowd\trhdr\cellx1000\intbl{\field{\*\fldinst HYPERLINK "https://x"}{\fldrslt c}}\cell\row\pard\par}`
	if got, want := mustMarkdown(t, in), "| [c](<https://x>) |\n| --- |\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFromReader(t *testing.T) {
	c, err := New(WithFormat(FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.FromReader(strings.NewReader(`{\rtf1\ansi Hi\par}`))
	if err != nil {
		t.Fatal(err)
	}
	if got != "Hi\n" {
		t.Fatalf("got %q", got)
	}
	l, err := New(WithFormat(FormatMarkdown), WithLimits(Limits{MaxInputBytes: 4}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.FromReader(strings.NewReader(`{\rtf1\ansi Hi\par}`)); !errors.Is(err, ErrLimit) {
		t.Fatalf("err = %v", err)
	}
}

func TestTwoSkippedImagesReport(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, `{\rtf1\ansi{\pict\wmetafile\picw1\pich1 00ff}{\pict\wmetafile\picw1\pich1 00fe}}`)
	if res.Report.Images != 2 || res.Report.ImagesSkipped != 2 {
		t.Fatalf("report = %+v", res.Report)
	}
	if len(res.Report.Diagnostics) != 2 {
		t.Fatalf("diagnostics = %+v", res.Report.Diagnostics)
	}
}

func TestMarkdownExtraHeaderRow(t *testing.T) {
	in := `{\rtf1\ansi\trowd\trhdr\cellx1000\intbl A\cell\row\trowd\trhdr\cellx1000\intbl B\cell\row\pard\par}`
	c, err := New(WithFormat(FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, in)
	if want := "| A |\n| --- |\n| B |\n"; res.Output != want {
		t.Fatalf("got %q want %q", res.Output, want)
	}
	if !hasDiagnostic(res.Report, DiagnosticTableExtraHeader) {
		t.Fatalf("missing diagnostic: %+v", res.Report.Diagnostics)
	}
}

func TestMarkdownOrderedInsideBullet(t *testing.T) {
	in := `{\rtf1\ansi\pard\ls1\ilvl0 bullet\par\pard\ls2\ilvl1\pnlvlbody ordered\par}`
	got := mustMarkdown(t, in)
	if want := "- bullet\n    1. ordered\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestHTMLRichGolden(t *testing.T) {
	in := `{\rtf1\ansi{\fonttbl{\f0 Arial;}}{\colortbl;\red255\green0\blue0;}` +
		`\pard\f0\fs20 Plain {\b bold} {\i italic} {\ul under}.\par` +
		`\outlinelevel0 Head\par\pard\ls1\ilvl0 item\par` +
		`{\field{\*\fldinst HYPERLINK "https://example.com"}{\fldrslt link}}\par` +
		`\trowd\trhdr\cellx1000\cellx2000\intbl A\cell B\cell\row\pard Text{\footnote note}\par` +
		`{\pict\pngblip\picw1\pich1 89504e470d0a1a0a}\par}`
	want := `<p><span style="font-family:Arial;font-size:13px">Plain </span><strong><span style="font-family:Arial;font-size:13px">bold</span></strong><span style="font-family:Arial;font-size:13px"> </span><em><span style="font-family:Arial;font-size:13px">italic</span></em><span style="font-family:Arial;font-size:13px"> </span><u><span style="font-family:Arial;font-size:13px">under</span></u><span style="font-family:Arial;font-size:13px">.</span></p><h1><span style="font-family:Arial;font-size:13px">Head</span></h1><ul><li><span style="font-family:Arial;font-size:13px">item</span></li><li><a href="https://example.com"><span style="font-family:Arial;font-size:13px">link</span></a></li></ul><table><tr><th width="66"><span style="font-family:Arial;font-size:13px">A</span></th><th width="66"><span style="font-family:Arial;font-size:13px">B</span></th></tr></table><p><span style="font-family:Arial;font-size:13px">Text<sup id="fnref-1"><a href="#fn-1">1</a></sup></span></p><p><img src="data:image/png;base64,iVBORw0KGgo=" alt="embedded image" width="1" height="1"></p><section class="footnotes"><ol><li id="fn-1">note</li></ol></section>`
	if got := must(t, in); got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestMarkdownListAfterParagraph(t *testing.T) {
	in := `{\rtf1\ansi Summary:\par\pard\ls1\ilvl0 item\par}`
	if got, want := mustMarkdown(t, in), "Summary:\n\n- item\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownDeepItemWithoutParent(t *testing.T) {
	in := `{\rtf1\ansi\pard\ls1\ilvl1 deep\par}`
	if got, want := mustMarkdown(t, in), "- deep\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownCellTrailingParagraphBreak(t *testing.T) {
	in := `{\rtf1\ansi\trowd\trhdr\cellx1000\intbl A\par\cell\row\pard\par}`
	if got, want := mustMarkdown(t, in), "| A |\n| --- |\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownMergeDoesNotCrossRows(t *testing.T) {
	in := `{\rtf1\ansi\trowd\trhdr\cellx1000\cellx2000\intbl A\cell B\cell\row` +
		`\trowd\cellx1000\cellx2000\clmrg\intbl X\cell\row\pard\par}`
	c, err := New(WithFormat(FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, in)
	want := "| A | B |\n| --- | --- |\n| X |  |\n"
	if res.Output != want {
		t.Fatalf("got %q want %q", res.Output, want)
	}
}

func TestMarkdownBoldAcrossLink(t *testing.T) {
	in := `{\rtf1\ansi{\b x{\field{\*\fldinst HYPERLINK "https://u"}{\fldrslt c}}}\par}`
	if got, want := mustMarkdown(t, in), "**x**[**c**](<https://u>)\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownOrderedMarkerParen(t *testing.T) {
	if got, want := mustMarkdown(t, `{\rtf1\ansi 1) not a list\par}`), "1\\) not a list\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownIndentedHeadingMarker(t *testing.T) {
	if got, want := mustMarkdown(t, `{\rtf1\ansi  # not a heading\par}`), " \\# not a heading\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownFootnoteBodyLineStart(t *testing.T) {
	if got, want := mustMarkdown(t, `{\rtf1\ansi x{\footnote 1. y}\par}`), "x[^1]\n\n[^1]: 1\\. y\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFootnoteNumberingWithEmptyFootnote(t *testing.T) {
	in := `{\rtf1\ansi A{\footnote}{\footnote real}B\par}`
	got := must(t, in)
	for _, want := range []string{
		`id="fnref-1"`, `id="fnref-2"`,
		`<li id="fn-1"></li>`, `<li id="fn-2">real</li>`,
		`href="#fn-1"`, `href="#fn-2"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
	md := mustMarkdown(t, in)
	for _, want := range []string{"[^1]", "[^2]", "[^1]: \n", "[^2]: real\n"} {
		if !strings.Contains(md, want) {
			t.Fatalf("missing %q in %q", want, md)
		}
	}
}

func TestImageSizeLimitAppliesToBin(t *testing.T) {
	payload := "\x89PNG\r\n\x1a\n0123456789"
	in := `{\rtf1\ansi{\pict\pngblip\bin` + "18" + ` ` + payload + `}}`
	c, err := New(WithLimits(Limits{MaxImageBytes: 8}))
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, in)
	if strings.Contains(res.Output, "<img") {
		t.Fatalf("image not dropped: %q", res.Output)
	}
	if res.Report.Images != 1 || res.Report.ImagesSkipped != 1 {
		t.Fatalf("report = %+v", res.Report)
	}
}

func TestMarkdownNoOverEscape(t *testing.T) {
	cases := []struct{ in, want string }{
		{`{\rtf1\ansi 12# x\par}`, "12# x\n"},
		{`{\rtf1\ansi 1-2 x\par}`, "1-2 x\n"},
	}
	for _, tc := range cases {
		if got := mustMarkdown(t, tc.in); got != tc.want {
			t.Fatalf("in %q got %q want %q", tc.in, got, tc.want)
		}
	}
}

func TestListLevelClamped(t *testing.T) {
	in := `{\rtf1\ansi\pard\ls1\ilvl1000000000\pnlvlblt x\par}`
	start := time.Now()
	for _, c := range []*Converter{NewDefault(), mustConv(t, FormatMarkdown)} {
		res := mustConvert(t, c, in)
		if len(res.Output) > 1024 {
			t.Fatalf("output too large: %d bytes", len(res.Output))
		}
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("conversion too slow: %v", d)
	}
}

func mustConv(t *testing.T, f Format) *Converter {
	t.Helper()
	c, err := New(WithFormat(f))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLinkAcrossParagraphIsBalanced(t *testing.T) {
	in := `{\rtf1\ansi{\field{\*\fldinst HYPERLINK "https://x"}{\fldrslt a\par b}}}`
	got := must(t, in)
	if strings.Count(got, "<a ") != strings.Count(got, "</a>") {
		t.Fatalf("unbalanced anchor: %q", got)
	}
	if strings.Contains(got, "a</p>") && !strings.Contains(got, "</a></p>") {
		t.Fatalf("anchor crosses paragraph: %q", got)
	}
	md := mustMarkdown(t, in)
	if strings.Count(md, "](") != 1 {
		t.Fatalf("markdown link malformed: %q", md)
	}
}

func TestNestedFootnoteOrder(t *testing.T) {
	in := `{\rtf1\ansi A{\footnote x{\footnote y}}B\par}`
	got := must(t, in)
	if !strings.Contains(got, `<li id="fn-1">x</li>`) || !strings.Contains(got, `<li id="fn-2">y</li>`) {
		t.Fatalf("definitions out of order: %q", got)
	}
}

func TestTypedNilReader(t *testing.T) {
	var buf *bytes.Buffer
	c := NewDefault()
	if _, err := c.FromReader(buf); err == nil {
		t.Fatal("typed nil reader accepted")
	}
}

func TestMarkdownListIndentDoesNotLeak(t *testing.T) {
	cases := []struct{ in, want string }{
		{`{\rtf1\ansi\pard\ls1\ilvl0 a\par\pard b\par\pard\ls1\ilvl1 c\par}`, "- a\n\nb\n\n- c\n"},
		{`{\rtf1\ansi\pard\ls1\ilvl0 a\par\pard p\par\pard\ls1\ilvl2 c\par}`, "- a\n\np\n\n- c\n"},
	}
	for _, tc := range cases {
		if got := mustMarkdown(t, tc.in); got != tc.want {
			t.Fatalf("in %q got %q want %q", tc.in, got, tc.want)
		}
	}
}

func TestMarkdownStyledCellParagraphBreak(t *testing.T) {
	in := `{\rtf1\ansi\trowd\trhdr\cellx1000\intbl{\b A}\par\cell\row\pard\par}`
	if got, want := mustMarkdown(t, in), "| **A** |\n| --- |\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownExplicitLineBreakAtCellEndKept(t *testing.T) {
	in := `{\rtf1\ansi\trowd\trhdr\cellx1000\intbl a\line\cell\row\pard\par}`
	if got, want := mustMarkdown(t, in), "| a<br> |\n| --- |\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownLinkLabelStyleOverride(t *testing.T) {
	in := `{\rtf1\ansi{\b pre {\field{\*\fldinst HYPERLINK "https://a"}{\fldrslt {\b0 one}}} post}\par}`
	got := mustMarkdown(t, in)
	if strings.Contains(got, "****") {
		t.Fatalf("stray emphasis markers: %q", got)
	}
	if want := "**pre** [one](<https://a>) **post**\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownLinkEmptyLabel(t *testing.T) {
	in := `{\rtf1\ansi{\b pre {\field{\*\fldinst HYPERLINK "https://a"}{}} post}\par}`
	got := mustMarkdown(t, in)
	if strings.Contains(got, "****") {
		t.Fatalf("stray emphasis markers: %q", got)
	}
}

func TestUCSeedDefaultRestored(t *testing.T) {
	got := must(t, `{\rtf1\ansi \u8364?x}`)
	if !strings.Contains(got, "\u20acx") {
		t.Fatalf("surrogate skip lost: %q", got)
	}
	if strings.Contains(got, "?x") {
		t.Fatalf("skip character leaked: %q", got)
	}
}

func TestNestedFieldLinksSingleAnchor(t *testing.T) {
	in := `{\rtf1\ansi{\field{\*\fldinst HYPERLINK "https://a"}{\fldrslt A{\field{\*\fldinst HYPERLINK "https://b"}{\fldrslt B}}}}}`
	got := must(t, in)
	if strings.Count(got, "<a ") != 1 || strings.Count(got, "</a>") != 1 {
		t.Fatalf("anchors = %d: %q", strings.Count(got, "<a "), got)
	}
	md := mustMarkdown(t, in)
	if strings.Count(md, "](") != 1 {
		t.Fatalf("markdown links = %d: %q", strings.Count(md, "]("), md)
	}
}

func TestFootnoteContentRouting(t *testing.T) {
	in := `{\rtf1\ansi x{\footnote see {\field{\*\fldinst HYPERLINK "u"}{\fldrslt here}} and\tab tab}\par}`
	got := must(t, in)
	if !strings.Contains(got, "see here and") || !strings.Contains(got, "tab") {
		t.Fatalf("note body wrong: %q", got)
	}
	if strings.Contains(got, "here</p>") {
		t.Fatalf("note content leaked into body: %q", got)
	}
	if strings.Contains(got, `<a href="u">`) {
		t.Fatalf("footnote link leaked into body: %q", got)
	}
	if strings.Count(got, "fnref-") != 1 {
		t.Fatalf("refs = %d: %q", strings.Count(got, "fnref-"), got)
	}
}

func TestILvlZeroResetsLevel(t *testing.T) {
	in := `{\rtf1\ansi\pard\ls1\ilvl2 deep\par\ls1\ilvl0 top\par}`
	got := must(t, in)
	want := `<ul><ul><ul><li>deep</li></ul></ul><li>top</li></ul>`
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestHyperlinkInvalidUTF8Sanitised(t *testing.T) {
	in := []byte(`\field{\fldinst0HYPERLINK` + "\xff" + `{\fldrslt`)
	out, err := FromBytes(in)
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(out) {
		t.Fatalf("invalid utf8 in href: %q", out)
	}
	if !strings.Contains(out, "ÿ") {
		t.Fatalf("code page byte not decoded: %q", out)
	}
}

func TestFontNameInvalidUTF8Sanitised(t *testing.T) {
	got := must(t, "{\\rtf1\\ansi{\\fonttbl{\\f0 T\xe9st;}} \\f0 hi\\par}")
	if !utf8.ValidString(got) {
		t.Fatalf("invalid utf8: %q", got)
	}
	if !strings.Contains(got, "font-family:Tést") {
		t.Fatalf("font name not decoded: %q", got)
	}
}

func TestFootnoteInvalidUTF8Sanitised(t *testing.T) {
	got := must(t, "{\\rtf1\\ansi{\\footnote caf\xe9}body\\par}")
	if !utf8.ValidString(got) {
		t.Fatalf("invalid utf8: %q", got)
	}
	if !strings.Contains(got, "café") {
		t.Fatalf("note not decoded: %q", got)
	}
}

func TestFieldInstrHexEscape(t *testing.T) {
	in := `{\rtf1\ansi{\field{\*\fldinst HYPERLINK "http://x/\'e9"}{\fldrslt txt}}\par}`
	got := must(t, in)
	if strings.Contains(got, "<p>é") {
		t.Fatalf("escape leaked into text: %q", got)
	}
	if !strings.Contains(got, `href="http://x/é"`) {
		t.Fatalf("href not decoded: %q", got)
	}
}

func TestStyledLinkBalanced(t *testing.T) {
	in := `{\rtf1\ansi \b pre {\field{\*\fldinst HYPERLINK "http://a"}{\fldrslt text}} post\par}`
	got := must(t, in)
	if strings.Count(got, "<a ") != strings.Count(got, "</a>") {
		t.Fatalf("unbalanced anchor: %q", got)
	}
	if strings.Contains(got, "text</strong>") {
		t.Fatalf("tags crossed: %q", got)
	}
	if !strings.Contains(got, "post</strong>") {
		t.Fatalf("style not reopened: %q", got)
	}
}

func TestFootnoteRefInsideLinkNoNestedAnchor(t *testing.T) {
	in := `{\rtf1\ansi{\field{\*\fldinst HYPERLINK "http://a"}{\fldrslt a{\footnote n}b}}\par}`
	got := must(t, in)
	if strings.Count(got, "<a ") != 1 {
		t.Fatalf("nested anchors: %q", got)
	}
	if !strings.Contains(got, `<sup>1</sup>`) {
		t.Fatalf("bare ref missing: %q", got)
	}
	if !strings.Contains(got, "b</a>") {
		t.Fatalf("link text after ref lost: %q", got)
	}
}

func TestWordTableFullyReachable(t *testing.T) {
	// lookupWord probes 32 slots; insertWord probes the whole table. Verify that
	// no registered word falls outside the lookup window.
	for _, slot := range wordTable {
		if slot.key == "" {
			continue
		}
		if got := lookupWord([]byte(slot.key)); got != slot.id {
			t.Fatalf("word %q: lookup = %d, want %d", slot.key, got, slot.id)
		}
	}
}

func TestTableMergeSpecOrder(t *testing.T) {
	in := `{\rtf1\ansi\trowd\trgaph108\trleft-108\clmgf\cellx2160\clmrg\cellx4320\clmrg\cellx6480\pard\intbl A\cell B\cell C\cell\row\pard\par}`
	got := must(t, in)
	if !strings.Contains(got, `colspan="3"`) {
		t.Fatalf("merge not applied: %q", got)
	}
	if !strings.Contains(got, ">A B C</") {
		t.Fatalf("merged content wrong: %q", got)
	}
	if strings.Count(got, "<td") != 1 {
		t.Fatalf("cells = %d: %q", strings.Count(got, "<td"), got)
	}
}

func TestNestedTableItapCollapses(t *testing.T) {
	in := `{\rtf1\ansi\trowd\trhdr\cellx2000\cellx4000\pard\intbl A\itap2\trowd\cellx1000 i\cell\row\itap1\cell B\cell\row\pard\par}`
	got := must(t, in)
	if strings.Count(got, "<table>") != 1 || strings.Count(got, "<tr>") != 1 {
		t.Fatalf("nested table leaked: %q", got)
	}
	if !strings.Contains(got, ">Ai") {
		t.Fatalf("nested content lost: %q", got)
	}
}

func TestSymbolsInIgnoredDestination(t *testing.T) {
	if got, want := must(t, `{\rtf1 A{\header x\~y}C}`), "<p>AC</p>"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if got, want := must(t, `{\rtf1 A{\*\generator x\~y}C}`), "<p>AC</p>"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestUnicodeSkipFallbackSymbol(t *testing.T) {
	got := must(t, `{\rtf1\uc1\u8364\~x}`)
	if !strings.Contains(got, "\u20ac") || !strings.Contains(got, "x") {
		t.Fatalf("skip ate text: %q", got)
	}
}

func TestNULReplaced(t *testing.T) {
	got := must(t, "{\\rtf1 a\x00b}")
	if strings.ContainsRune(got, 0) {
		t.Fatalf("NUL in output: %q", got)
	}
	if !strings.Contains(got, "a\uFFFDb") {
		t.Fatalf("replacement missing: %q", got)
	}
}

func TestMarkdownFourLeadingSpaces(t *testing.T) {
	got := mustMarkdown(t, `{\rtf1\pard     code here\par}`)
	if strings.HasPrefix(got, "    ") {
		t.Fatalf("code block indentation: %q", got)
	}
	if !strings.HasPrefix(got, "   &#32;") {
		t.Fatalf("leading spaces not neutralised: %q", got)
	}
}

func TestDiagnosticKindValuesMatch(t *testing.T) {
	if int(DiagnosticImageSkipped) != int(render.KindImageSkipped) ||
		int(DiagnosticTableRaggedRow) != int(render.KindTableRaggedRow) {
		t.Fatal("public diagnostic kinds drifted from render kinds")
	}
}

func TestImageGoalSizeWins(t *testing.T) {
	in := `{\rtf1\ansi{\pict\pngblip\picwgoal960\pichgoal480\picw100\pich50 89504e470d0a1a0a}}`
	got := must(t, in)
	if !strings.Contains(got, `width="64"`) || !strings.Contains(got, `height="32"`) {
		t.Fatalf("goal size not used: %q", got)
	}
	if strings.Contains(got, `width="100"`) {
		t.Fatalf("source size overrode goal: %q", got)
	}
}

func TestImageSourceSizeFallback(t *testing.T) {
	in := `{\rtf1\ansi{\pict\pngblip\picw100\pich50 89504e470d0a1a0a}}`
	got := must(t, in)
	if !strings.Contains(got, `width="100"`) || !strings.Contains(got, `height="50"`) {
		t.Fatalf("fallback size missing: %q", got)
	}
}

func TestMetafileGoalSize(t *testing.T) {
	in := `{\rtf1\ansi{\pict\wmetafile8\picwgoal8610\pichgoal3840\picw17066\pich8176 010009000003}}`
	c, err := New(WithKeepUnsupportedImages(true))
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.FromBytes([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `width="574"`) || !strings.Contains(got, `height="256"`) {
		t.Fatalf("metafile goal not used: %q", got)
	}
}

func TestMetafilePlaceholderHandler(t *testing.T) {
	c, err := New(WithImageHandler(func(_ context.Context, img Image) (string, error) {
		switch img.Format {
		case ImageWMF, ImageEMF:
			return "/assets/metafile-unavailable.png", nil
		}
		return "/assets/image", nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.FromBytes([]byte(`{\rtf1\ansi{\pict\wmetafile8\picwgoal960\pichgoal480\picw100\pich50 010009000003}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`src="/assets/metafile-unavailable.png"`,
		`width="64"`,
		`height="32"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
}

func TestDIBHandlerGetsBMP(t *testing.T) {
	dib := make([]byte, 40+8+4)
	dib[0] = 40
	dib[4] = 1
	dib[8] = 1
	dib[12] = 1
	dib[14] = 8
	dib[20] = 4
	dib[32] = 2
	var got Image
	c, err := New(WithImageHandler(func(_ context.Context, img Image) (string, error) {
		got = img
		return "/x", nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	in := `{\rtf1\ansi{\pict\dibitmap\picwgoal15\pichgoal15 ` + hex.EncodeToString(dib) + `}}`
	if _, err := c.FromBytes([]byte(in)); err != nil {
		t.Fatal(err)
	}
	if got.Format != ImageDIB || got.MIME != "image/bmp" {
		t.Fatalf("format=%v mime=%q", got.Format, got.MIME)
	}
	if len(got.Data) < 2 || string(got.Data[:2]) != "BM" {
		t.Fatalf("DIB not wrapped as BMP: % x", got.Data[:min(8, len(got.Data))])
	}
}

func TestWMFDetectedWithoutKeyword(t *testing.T) {
	in := `{\rtf1\ansi{\pict\picwgoal960\pichgoal480 d7cdc69a000000000000000000000000}}`
	got := ImageUnknown
	c, err := New(WithImageHandler(func(_ context.Context, img Image) (string, error) {
		got = img.Format
		return "/x", nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.FromBytes([]byte(in)); err != nil {
		t.Fatal(err)
	}
	if got != ImageWMF {
		t.Fatalf("format=%v", got)
	}
	// Without a handler and without keep, WMF must be dropped.
	if out := must(t, in); strings.Contains(out, "<img") {
		t.Fatalf("keywordless WMF not dropped: %q", out)
	}
}

func TestEMFDetectedAndKept(t *testing.T) {
	emf := make([]byte, 88)
	emf[0] = 1
	emf[4] = 88
	copy(emf[40:44], " EMF")
	var got Image
	c, err := New(WithImageHandler(func(_ context.Context, img Image) (string, error) {
		got = img
		return "/emf", nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	in := `{\rtf1\ansi{\pict\picwgoal960\pichgoal480 ` + hex.EncodeToString(emf) + `}}`
	if _, err := c.FromBytes([]byte(in)); err != nil {
		t.Fatal(err)
	}
	if got.Format != ImageEMF || got.MIME != "image/emf" {
		t.Fatalf("format=%v mime=%q", got.Format, got.MIME)
	}
	keep, err := New(WithKeepUnsupportedImages(true))
	if err != nil {
		t.Fatal(err)
	}
	out, err := keep.FromBytes([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "data:image/emf;base64,") {
		t.Fatalf("emf not kept: %q", out)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
