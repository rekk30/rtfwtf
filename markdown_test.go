package rtfwtf

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func mustMarkdown(t *testing.T, in string) string {
	t.Helper()
	c, err := New(WithFormat(FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.FromBytes([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func mustConvert(t *testing.T, c *Converter, in string) Result {
	t.Helper()
	res, err := c.ConvertBytes([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestMarkdownParagraphs(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"one", `{\rtf1\ansi Hello\par}`, "Hello\n"},
		{"two", `{\rtf1\ansi one\par two\par}`, "one\n\ntwo\n"},
		{"empty", "", ""},
		{"heading", `{\rtf1\ansi\outlinelevel0 Title\par}`, "# Title\n"},
		{"heading level", `{\rtf1\ansi\outlinelevel2 Title\par}`, "### Title\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mustMarkdown(t, tc.in); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestMarkdownInline(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"bold", `{\rtf1\ansi{\b Bold}\par}`, "**Bold**\n"},
		{"italic", `{\rtf1\ansi{\i italic}\par}`, "*italic*\n"},
		{"strike", `{\rtf1\ansi{\strike gone}\par}`, "~~gone~~\n"},
		{"mixed", `{\rtf1\ansi{\b Bold} and {\i italic}\par}`, "**Bold** and *italic*\n"},
		{"nested", `{\rtf1\ansi{\b bold {\i both} bold}\par}`, "**bold *both* bold**\n"},
		{"underline dropped", `{\rtf1\ansi{\ul under}\par}`, "under\n"},
		{"super", `{\rtf1\ansi x{\super 2}\par}`, "x<sup>2</sup>\n"},
		{"sub", `{\rtf1\ansi H{\sub 2}O\par}`, "H<sub>2</sub>O\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mustMarkdown(t, tc.in); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestMarkdownLists(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"bullet", `{\rtf1\ansi\pard\ls1\ilvl0 first\par\pard\ls1\ilvl0 second\par}`, "- first\n- second\n"},
		{"nested", `{\rtf1\ansi\pard\ls1\ilvl0 one\par\pard\ls1\ilvl1 nested\par}`, "- one\n    - nested\n"},
		{"ordered", `{\rtf1\ansi{\*\listtable{\list\listtemplateid1{\listlevel\levelnfc0{\leveltext\'02\'00.;}{\levelnumbers\'01;}}\listid1}}{\*\listoverridetable{\listoverride\listid1\listoverridecount0\ls1}}\pard\ls1\ilvl0 one\par\pard\ls1\ilvl0 two\par}`, "1. one\n1. two\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mustMarkdown(t, tc.in); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestMarkdownLinks(t *testing.T) {
	in := `{\rtf1\ansi{\field{\*\fldinst HYPERLINK "https://example.com"}{\fldrslt click}}}\par`
	got := mustMarkdown(t, in)
	if want := "[click](<https://example.com>)\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownDropsUnsafeLinks(t *testing.T) {
	cases := []struct{ name, url string }{
		{"javascript", "javascript:alert(1)"},
		{"javascript case", "JaVaScRiPt:alert(1)"},
		{"data", "data:text/html,<script>"},
		{"vbscript", "vbscript:msgbox(1)"},
		{"entity colon", "javascript&#58;alert(1)"},
		{"hex entity letter", "&#x6a;avascript:alert(1)"},
		{"percent colon", "javascript%3Aalert(1)"},
		{"percent letter", "%6Aavascript:alert(1)"},
		{"encoded data", "data%3Atext/html,foo"},
		{"raw tab", "java\tscript:alert(1)"},
		{"raw nul", "java\x00script:alert(1)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := `{\rtf1\ansi{\field{\*\fldinst HYPERLINK "` + tc.url + `"}{\fldrslt click}}}\par`
			got := mustMarkdown(t, in)
			if strings.Contains(got, "](") {
				t.Fatalf("unsafe link emitted: %q", got)
			}
			if !strings.Contains(got, "click") {
				t.Fatalf("link text missing: %q", got)
			}
		})
	}
}

func TestMarkdownLinkDestinationEscaped(t *testing.T) {
	in := `{\rtf1\ansi{\field{\*\fldinst HYPERLINK "https://example.com/a b?x=1&y=two's"}{\fldrslt click}}}\par`
	got := mustMarkdown(t, in)
	want := "[click](<https://example.com/a%20b?x=1&amp;y=two%27s>)\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownImageDestinationEscaped(t *testing.T) {
	src := "https://cdn.example/a'b\"c&d|e\\f<g>h\x01i\tj\nk\rl"
	c, err := New(
		WithFormat(FormatMarkdown),
		WithImageHandler(func(context.Context, Image) (string, error) { return src, nil }),
	)
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, `{\rtf1\ansi{\pict\pngblip\picw1\pich1 89504e470d0a1a0a}}`)
	want := "![embedded image](<https://cdn.example/a%27b%22c&amp;d%7Ce%5Cf%3Cg%3Eh%01i%09j%20k%20l>)\n"
	if res.Output != want {
		t.Fatalf("got %q want %q", res.Output, want)
	}
}

func TestMarkdownTable(t *testing.T) {
	in := `{\rtf1\ansi\trowd\trhdr\cellx1000\cellx2000\intbl A\cell B\cell\row\trowd\cellx1000\cellx2000\intbl 1\cell 2\cell\row\pard\par}`
	got := mustMarkdown(t, in)
	want := "| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownTableIgnoresWidth(t *testing.T) {
	got := mustMarkdown(t, `{\rtf1\ansi\trowd\trwWidth4900\trftsWidth2\cellx480\cellx975\intbl A\cell B\cell\row\pard\par}`)
	want := "|  |  |\n| --- | --- |\n| A | B |\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownTableWithoutHeader(t *testing.T) {
	c, err := New(WithFormat(FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, `{\rtf1\ansi\trowd\cellx1000\cellx2000\intbl A\cell B\cell\row\pard\par}`)
	want := "|  |  |\n| --- | --- |\n| A | B |\n"
	if res.Output != want {
		t.Fatalf("got %q want %q", res.Output, want)
	}
	if !hasDiagnostic(res.Report, DiagnosticTableNoHeader) {
		t.Fatalf("missing no-header diagnostic: %+v", res.Report.Diagnostics)
	}
}

func TestMarkdownTableColspanFlattened(t *testing.T) {
	c, err := New(WithFormat(FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, `{\rtf1\ansi\trowd\trhdr\clmgf\cellx1000\cell\clmrg\cellx2000\cell\row\pard\par}`)
	want := "|  |\n| --- |\n"
	if res.Output != want {
		t.Fatalf("got %q want %q", res.Output, want)
	}
	if !hasDiagnostic(res.Report, DiagnosticTableFlattened) {
		t.Fatalf("missing flatten diagnostic: %+v", res.Report.Diagnostics)
	}
}

func TestMarkdownTableRagged(t *testing.T) {
	c, err := New(WithFormat(FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, `{\rtf1\ansi\trowd\trhdr\cellx1000\cellx2000\intbl A\cell B\cell\row\trowd\cellx1000\intbl only\cell\row\pard\par}`)
	want := "| A | B |\n| --- | --- |\n| only |  |\n"
	if res.Output != want {
		t.Fatalf("got %q want %q", res.Output, want)
	}
	if !hasDiagnostic(res.Report, DiagnosticTableRaggedRow) {
		t.Fatalf("missing ragged diagnostic: %+v", res.Report.Diagnostics)
	}
}

func TestMarkdownFootnote(t *testing.T) {
	got := mustMarkdown(t, `{\rtf1\ansi Text{\footnote note}\par}`)
	want := "Text[^1]\n\n[^1]: note\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownEscaping(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"html", `{\rtf1\ansi <script>alert(1)</script>\par}`, "&lt;script>alert(1)&lt;/script>\n"},
		{"emphasis", `{\rtf1\ansi 2*3*4\par}`, "2\\*3\\*4\n"},
		{"brackets", `{\rtf1\ansi [x](y)\par}`, "\\[x\\](y)\n"},
		{"ampersand", `{\rtf1\ansi a & b\par}`, "a &amp; b\n"},
		{"list marker", `{\rtf1\ansi 1. not a list\par}`, "1\\. not a list\n"},
		{"dash marker", `{\rtf1\ansi - not a list\par}`, "\\- not a list\n"},
		{"heading marker", `{\rtf1\ansi # not a heading\par}`, "\\# not a heading\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mustMarkdown(t, tc.in); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestMarkdownTableCellPipeEscaped(t *testing.T) {
	got := mustMarkdown(t, `{\rtf1\ansi\trowd\trhdr\cellx1000\intbl a|b\cell\row\pard\par}`)
	want := "| a\\|b |\n| --- |\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func hasDiagnostic(r Report, kind DiagnosticKind) bool {
	for _, d := range r.Diagnostics {
		if d.Kind == kind {
			return true
		}
	}
	return false
}

func TestImageHandler(t *testing.T) {
	const png = `{\rtf1\ansi{\pict\pngblip\picw1\pich1\picwgoal15\pichgoal15 89504e470d0a1a0a}}`
	c, err := New(
		WithFormat(FormatMarkdown),
		WithImageHandler(func(_ context.Context, img Image) (string, error) {
			if img.Index != 0 {
				t.Errorf("index = %d", img.Index)
			}
			if img.Format != ImagePNG {
				t.Errorf("format = %v", img.Format)
			}
			if len(img.Data) == 0 {
				t.Error("empty data")
			}
			return "https://cdn.example/x.png", nil
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, png)
	want := "![embedded image](<https://cdn.example/x.png>)\n"
	if res.Output != want {
		t.Fatalf("got %q want %q", res.Output, want)
	}
	if res.Report.Images != 1 || res.Report.ImagesSkipped != 0 {
		t.Fatalf("report = %+v", res.Report)
	}
}

func TestMarkdownImageWithoutHandlerSkipped(t *testing.T) {
	c, err := New(WithFormat(FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, `{\rtf1\ansi{\pict\pngblip\picw1\pich1 89504e470d0a1a0a}}`)
	if res.Output != "" {
		t.Fatalf("got %q", res.Output)
	}
	if res.Report.Images != 1 || res.Report.ImagesSkipped != 1 {
		t.Fatalf("report = %+v", res.Report)
	}
	if !hasDiagnostic(res.Report, DiagnosticImageSkipped) {
		t.Fatalf("missing diagnostic: %+v", res.Report.Diagnostics)
	}
}

func TestHTMLImageWithoutHandlerInlines(t *testing.T) {
	res := mustConvert(t, NewDefault(), `{\rtf1\ansi{\pict\pngblip\picw1\pich1 89504e470d0a1a0a}}`)
	if !strings.Contains(res.Output, "data:image/png;base64,") {
		t.Fatalf("got %q", res.Output)
	}
	if res.Report.ImagesSkipped != 0 {
		t.Fatalf("report = %+v", res.Report)
	}
}

func TestImageSkipSentinel(t *testing.T) {
	c, err := New(
		WithFormat(FormatHTML),
		WithImageHandler(func(context.Context, Image) (string, error) {
			return "", ErrSkipImage
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, `{\rtf1\ansi{\pict\pngblip\picw1\pich1 89504e470d0a1a0a}}`)
	if strings.Contains(res.Output, "<img") {
		t.Fatalf("got %q", res.Output)
	}
	if res.Report.ImagesSkipped != 1 {
		t.Fatalf("report = %+v", res.Report)
	}
}

func TestImageHandlerErrors(t *testing.T) {
	boom := errors.New("boom")
	c, err := New(WithImageHandler(func(context.Context, Image) (string, error) { return "", boom }))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.ConvertBytes([]byte(`{\rtf1\ansi{\pict\pngblip\picw1\pich1 89504e470d0a1a0a}}`))
	if !errors.Is(err, ErrImageHandler) || !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}

	c, err = New(WithImageHandler(func(context.Context, Image) (string, error) { return "", nil }))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.ConvertBytes([]byte(`{\rtf1\ansi{\pict\pngblip\picw1\pich1 89504e470d0a1a0a}}`))
	if !errors.Is(err, ErrImageHandler) {
		t.Fatalf("empty src accepted: %v", err)
	}
}

func TestImageHandlerSeesWMF(t *testing.T) {
	var seen ImageFormat
	c, err := New(WithImageHandler(func(_ context.Context, img Image) (string, error) {
		seen = img.Format
		return "u", nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	mustConvert(t, c, `{\rtf1\ansi{\pict\wmetafile\picw1\pich1 00ff}}`)
	if seen != ImageWMF {
		t.Fatalf("format = %v", seen)
	}
}

func TestLimits(t *testing.T) {
	small := mustConvertLimit(t, Limits{MaxOutputBytes: 4}, `{\rtf1\ansi Hello\par}`, FormatHTML)
	if !errors.Is(small, ErrLimit) {
		t.Fatalf("err = %v", small)
	}
	if err := mustConvertLimit(t, Limits{MaxInputBytes: 4}, `{\rtf1\ansi Hello\par}`, FormatHTML); !errors.Is(err, ErrLimit) {
		t.Fatalf("err = %v", err)
	}
	if err := mustConvertLimit(t, Limits{MaxDepth: 3}, `{\rtf1\ansi{{\{{x}}}}`, FormatHTML); !errors.Is(err, ErrLimit) {
		t.Fatalf("err = %v", err)
	}
	if err := mustConvertLimit(t, Limits{MaxGroups: 2}, `{\rtf1\ansi{}{}{}{}}`, FormatHTML); !errors.Is(err, ErrLimit) {
		t.Fatalf("err = %v", err)
	}
}

func mustConvertLimit(t *testing.T, l Limits, in string, f Format) error {
	t.Helper()
	c, err := New(WithFormat(f), WithLimits(l))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.ConvertBytes([]byte(in))
	return err
}

func TestImageSizeLimitSkips(t *testing.T) {
	c, err := New(WithLimits(Limits{MaxImageBytes: 4}))
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, `{\rtf1\ansi{\pict\pngblip\picw1\pich1 89504e470d0a1a0a}}`)
	if strings.Contains(res.Output, "<img") {
		t.Fatalf("got %q", res.Output)
	}
	if res.Report.ImagesSkipped != 1 {
		t.Fatalf("report = %+v", res.Report)
	}
}

func TestNewRejectsUnknownFormat(t *testing.T) {
	if _, err := New(WithFormat(Format(9))); err == nil {
		t.Fatal("unknown format accepted")
	}
}

func TestRenderKey(t *testing.T) {
	html, err := New()
	if err != nil {
		t.Fatal(err)
	}
	html2, err := New()
	if err != nil {
		t.Fatal(err)
	}
	md, err := New(WithFormat(FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	if html.key == "" {
		t.Fatal("empty key")
	}
	if html.key != html2.key {
		t.Fatal("key not stable")
	}
	if html.key == md.key {
		t.Fatal("key ignores format")
	}
	part, err := New(WithRenderKeyPart("schema=2"))
	if err != nil {
		t.Fatal(err)
	}
	if part.key == html.key {
		t.Fatal("key ignores parts")
	}
}

func TestMarkdownUTF8(t *testing.T) {
	c, err := New(WithFormat(FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, "{\\rtf1\\ansi \\'93hi\\'94 \\u8364?}")
	if !utf8.ValidString(res.Output) {
		t.Fatalf("invalid utf8: %q", res.Output)
	}
}

func FuzzMarkdown(f *testing.F) {
	f.Add([]byte(`{\rtf1\ansi{\b Bold} and {\field{\*\fldinst HYPERLINK "https://x"}{\fldrslt click}}\par}`))
	f.Add([]byte(`{\rtf1\ansi\trowd\trhdr\cellx1000\intbl A\cell\row\pard\par}`))
	f.Add([]byte(`{\rtf1\ansi a|b <script> *x* 1. y\par}`))
	f.Add([]byte(`{\rtf1\ansi{\pict\pngblip\picw1\pich1 89504e470d0a1a0a}}`))
	f.Add([]byte(`{\rtf1\ansi \u8364? \u-10179?\u-8704?}`))
	f.Add([]byte(`{\rtf1\ansi\pard\ls1\ilvl0 a\par\pard\ls1\ilvl1 b\par}`))
	f.Add([]byte(`{\rtf1\ansi{\field{\*\fldinst HYPERLINK "https://x"`))
	c, err := New(WithFormat(FormatMarkdown))
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		res, err := c.ConvertBytes(data)
		if err != nil {
			return
		}
		if !utf8.ValidString(res.Output) {
			t.Fatalf("invalid utf8: %q", res.Output)
		}
	})
}

func TestMarkdownTableMergedContent(t *testing.T) {
	got := mustMarkdown(t, `{\rtf1\ansi\trowd\trhdr\clmgf\cellx1000\intbl A\cell\clmrg\cellx2000 B\cell\row\pard\par}`)
	want := "| A B |\n| --- |\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownTrailingSpaceInsideStyle(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"trailing", `{\rtf1\ansi{\b Note: }rest\par}`, "**Note:** rest\n"},
		{"leading", `{\rtf1\ansi{\b  Bold}\par}`, " **Bold**\n"},
		{"trailing italic", `{\rtf1\ansi{\i word }next\par}`, "*word* next\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mustMarkdown(t, tc.in); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestResultMetadata(t *testing.T) {
	c, err := New(WithFormat(FormatMarkdown), WithRenderKeyPart("x"))
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, `{\rtf1\ansi Hello\par}`)
	if res.Format != FormatMarkdown {
		t.Fatalf("format = %v", res.Format)
	}
	if res.Report.OutputBytes != len(res.Output) {
		t.Fatalf("output bytes = %d, len = %d", res.Report.OutputBytes, len(res.Output))
	}
	if res.RenderKey != c.key || res.RenderKey == "" {
		t.Fatalf("render key = %q", res.RenderKey)
	}
}

func TestMarkdownLineBreak(t *testing.T) {
	if got, want := mustMarkdown(t, `{\rtf1\ansi a\line b\par}`), "a<br>b\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMarkdownImageInTableCell(t *testing.T) {
	c, err := New(
		WithFormat(FormatMarkdown),
		WithImageHandler(func(context.Context, Image) (string, error) { return "u", nil }),
	)
	if err != nil {
		t.Fatal(err)
	}
	res := mustConvert(t, c, `{\rtf1\ansi\trowd\trhdr\cellx1000\intbl{\pict\pngblip\picw1\pich1 89504e470d0a1a0a}\cell\row\pard\par}`)
	want := "| ![embedded image](<u>) |\n| --- |\n"
	if res.Output != want {
		t.Fatalf("got %q want %q", res.Output, want)
	}
}

func TestMarkdownWhitespaceOnlyStyledRun(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"all spaces then styled", `{\rtf1\ansi{\b   Bold}\par}`, "  **Bold**\n"},
		{"styled spaces chunk", `{\rtf1\ansi{\b \'20x}\par}`, " **x**\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mustMarkdown(t, tc.in); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}
