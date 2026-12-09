package rtfwtf

import (
	"strings"
	"testing"
)

func TestColorsFontsAndSize(t *testing.T) {
	in := `{\rtf1\ansi{\fonttbl{\f0 Arial;}}{\colortbl;\red255\green0\blue0;}\f0\fs20\cf1 red}`
	got := must(t, in)
	for _, want := range []string{"font-family:Arial", "font-size:13px", "color:#ff0000", "red"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
}

func TestBackgroundColor(t *testing.T) {
	in := `{\rtf1\ansi{\colortbl;\red255\green255\blue0;}\highlight1 yellow}`
	got := must(t, in)
	if !strings.Contains(got, "background-color:#ffff00") {
		t.Fatalf("got %q", got)
	}
}

func TestAlignment(t *testing.T) {
	got := must(t, `{\rtf1\ansi\qc centered\par\qr right\par}`)
	if !strings.Contains(got, `<p style="text-align:center">`) || !strings.Contains(got, `<p style="text-align:right">`) {
		t.Fatalf("got %q", got)
	}
}

func TestHeadingOutlineLevel(t *testing.T) {
	got := must(t, `{\rtf1\ansi\outlinelevel0 Title\par}`)
	if !strings.Contains(got, "<h1>Title</h1>") {
		t.Fatalf("got %q", got)
	}
}

func TestHeadingStyle(t *testing.T) {
	in := `{\rtf1\ansi{\stylesheet{\s1 Heading 1;}}\s1 Title\par}`
	got := must(t, in)
	if !strings.Contains(got, "<h1>Title</h1>") {
		t.Fatalf("got %q", got)
	}
}

func TestNestedFormatting(t *testing.T) {
	got := must(t, `{\rtf1\ansi{\b bold {\i both} bold} plain}`)
	norm := strings.ReplaceAll(got, "</strong><strong>", "")
	if !strings.Contains(norm, "<strong>bold <em>both</em> bold</strong> plain") {
		t.Fatalf("got %q", got)
	}
}

func TestEscapedCharacters(t *testing.T) {
	got := must(t, `{\rtf1\ansi \{x\} \\ \~}`)
	if !strings.Contains(got, "{x} \\") {
		t.Fatalf("got %q", got)
	}
	if !strings.Contains(got, "\u00a0") {
		t.Fatalf("nbsp missing: %q", got)
	}
}

func TestSpecialCharacters(t *testing.T) {
	got := must(t, `{\rtf1\ansi\emdash\endash\lquote x\rquote}`)
	for _, want := range []string{"\u2014", "\u2013", "\u2018", "\u2019"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
}

func TestUcSkip(t *testing.T) {
	got := must(t, `{\rtf1\ansi\uc2\u8364?? euro}`)
	if !strings.Contains(got, "\u20ac") || strings.Contains(got, "??") {
		t.Fatalf("got %q", got)
	}
}

func TestFieldBookmarkFragment(t *testing.T) {
	in := `{\rtf1\ansi{\field{\*\fldinst HYPERLINK "https://example.com" \\l "frag"}{\fldrslt click}}}`
	got := must(t, in)
	if !strings.Contains(got, `href="https://example.com#frag"`) {
		t.Fatalf("got %q", got)
	}
}

func TestFieldWithoutLinkText(t *testing.T) {
	in := `{\rtf1\ansi{\field{\*\fldinst HYPERLINK "https://example.com"}{}}}`
	_ = must(t, in) // empty field result is allowed; it must not panic
}

func TestListOrdered(t *testing.T) {
	in := `{\rtf1\ansi{\*\listtable{\list\listtemplateid1{\listlevel\levelnfc0{\leveltext\'02\'00.;}{\levelnumbers\'01;}}\listid1}}{\*\listoverridetable{\listoverride\listid1\listoverridecount0\ls1}}\pard\ls1\ilvl0 one\par\pard\ls1\ilvl0 two\par}`
	got := must(t, in)
	if !strings.Contains(got, "<ol>") || strings.Count(got, "<li>") != 2 {
		t.Fatalf("got %q", got)
	}
}

func TestNestedList(t *testing.T) {
	in := `{\rtf1\ansi\pard\ls1\ilvl0 one\par\pard\ls1\ilvl1 nested\par}`
	got := must(t, in)
	if strings.Count(got, "<li>") != 2 || strings.Count(got, "<ul>") < 2 {
		t.Fatalf("got %q", got)
	}
}

func TestTableHeaderAndColspan(t *testing.T) {
	in := `{\rtf1\ansi\trowd\trhdr\clmgf\cellx1000\cell\clmrg\cellx2000\cell\row\pard\par}`
	got := must(t, in)
	if !strings.Contains(got, "<th") || !strings.Contains(got, `colspan="2"`) {
		t.Fatalf("got %q", got)
	}
}

func TestTableDoesNotSplitAcrossGroups(t *testing.T) {
	in := `{\rtf1\ansi{\pard\intbl\trowd\cellx1000 A\cell\row}{\pard\intbl\trowd\cellx1000 B\cell\row}\pard\par}`
	got := must(t, in)
	if strings.Count(got, "<table>") != 1 || strings.Count(got, "<tr>") != 2 {
		t.Fatalf("got %q", got)
	}
}

func TestFootnote(t *testing.T) {
	got := must(t, `{\rtf1\ansi Text{\footnote note}\par}`)
	if !strings.Contains(got, `id="fnref-1"`) || !strings.Contains(got, `<li id="fn-1">note</li>`) {
		t.Fatalf("got %q", got)
	}
}

func TestKeepUnsupportedImage(t *testing.T) {
	in := `{\rtf1\ansi{\pict\wmetafile\picw1\pich1 00ff}}`
	if got := must(t, in); strings.Contains(got, "<img") {
		t.Fatalf("default should drop wmf: %q", got)
	}
	c, err := New(WithKeepUnsupportedImages(true))
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.FromBytes([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "data:image/wmf;base64,") {
		t.Fatalf("got %q", got)
	}
}

func TestEmptyInput(t *testing.T) {
	if got := must(t, ""); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestNilReader(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.FromReader(nil); err == nil {
		t.Fatal("nil reader accepted")
	}
}

func TestDeepGroups(t *testing.T) {
	in := `{\rtf1\ansi ` + strings.Repeat("{", 1000) + "deep" + strings.Repeat("}", 1000) + `}`
	got := must(t, in)
	if !strings.Contains(got, "deep") {
		t.Fatalf("got %q", got)
	}
}

func TestDuplicateAndMissingGroups(t *testing.T) {
	got := must(t, `{\rtf1\ansi }}}`)
	if got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestCodePage1251(t *testing.T) {
	got := must(t, "{\\rtf1\\ansi\\ansicpg1251 \\'cf\\'f0\\'e8\\'e2\\'e5\\'f2}")
	if !strings.Contains(got, "Привет") {
		t.Fatalf("got %q", got)
	}
}

func TestStyleResetPlain(t *testing.T) {
	got := must(t, `{\rtf1\ansi\b bold\plain normal}`)
	if strings.Contains(got, "<strong>normal") {
		t.Fatalf("plain did not reset: %q", got)
	}
}

func TestStrictOption(t *testing.T) {
	c, err := New(WithStrict(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.FromBytes([]byte(`{\rtf1\ansi`)); err == nil {
		t.Fatal("strict accepted unbalanced input")
	}
}

func TestTableMergedContent(t *testing.T) {
	in := `{\rtf1\ansi\trowd\trhdr\clmgf\cellx1000\intbl A\cell\clmrg\cellx2000 B\cell\row\pard\par}`
	got := must(t, in)
	want := `<table><tr><th width="66" colspan="2">A B</th></tr></table>`
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
