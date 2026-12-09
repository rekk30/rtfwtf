package rtfwtf

import (
	"context"
	"strings"
	"testing"
)

func TestParserResetClearsCodePage(t *testing.T) {
	p := newParser(options{format: FormatHTML, limits: DefaultLimits})
	p.reset(context.Background(), []byte(`{\rtf1\ansi\ansicpg1251 \'cf\'f0\'e8\'e2\'e5\'f2}`))
	if _, err := p.run(); err != nil {
		t.Fatal(err)
	}
	p.reset(context.Background(), []byte(`{\rtf1\ansi \'e9}`))
	res, err := p.run()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := res.Output, "<p>é</p>"; got != want {
		t.Fatalf("code page leaked across reset: got %q want %q", got, want)
	}
}

func TestInvalidColorIndexDoesNotEmitStraySpan(t *testing.T) {
	got := must(t, `{\rtf1\ansi\cf9 red}`)
	if want := "<p>red</p>"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestIntblTextBeforeTrowd(t *testing.T) {
	got := must(t, `{\rtf1\ansi\intbl A\cell\row}`)
	if want := "<table><tr><td>A</td></tr></table>"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestHugeFontSizeIsBounded(t *testing.T) {
	got := must(t, `{\rtf1\ansi\fs999999999999999999999 text}`)
	if len(got) > 60 {
		t.Fatalf("font size was not bounded: %q", got)
	}
}

func TestDIBPaletteOffset(t *testing.T) {
	// 1x1 8-bit DIB with two palette entries.
	dib := make([]byte, 40+8+4)
	dib[0] = 40
	dib[4] = 1
	dib[8] = 1
	dib[12] = 1
	dib[14] = 8
	dib[20] = 4
	dib[32] = 2

	bmp := dibToBMP(dib)
	off := int(bmp[10]) | int(bmp[11])<<8 | int(bmp[12])<<16 | int(bmp[13])<<24
	if want := 14 + 40 + 8; off != want {
		t.Fatalf("bfOffBits = %d, want %d", off, want)
	}
}

func TestHugeUnicodeValueDoesNotPanic(t *testing.T) {
	got := must(t, `{\rtf1\ansi\u9999999999?}`)
	if got == "" {
		t.Fatal("empty output")
	}
}

func TestInvalidHexEscapeDoesNotWriteNUL(t *testing.T) {
	got := must(t, `{\rtf1\ansi \'zz}`)
	if strings.ContainsRune(got, '\x00') {
		t.Fatalf("NUL in output: %q", got)
	}
}

func TestStrictRejectsExtraClosingBrace(t *testing.T) {
	c, err := New(WithStrict(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.FromBytes([]byte(`{\rtf1\ansi }}`)); err == nil {
		t.Fatal("strict accepted an extra closing brace")
	}
}

func TestSwitchListTypeAtSameLevel(t *testing.T) {
	got := must(t, `{\rtf1\ansi\pard\ls1\ilvl0\pnlvlblt one\par\pard\ls1\ilvl0\pnlvlbody two\par}`)
	if got == "" {
		t.Fatal("empty output")
	}
}
