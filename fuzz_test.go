package rtfwtf

import (
	"testing"
	"unicode/utf8"
)

func FuzzFromBytes(f *testing.F) {
	seeds := []string{
		"",
		`{\rtf1\ansi Hello\par}`,
		`{\rtf1\ansi{\b bold}{\i italic}\par}`,
		`{\rtf1\ansi{\field{\*\fldinst HYPERLINK "https://example.com"}{\fldrslt click}}}`,
		`{\rtf1\ansi\trowd\cellx1000 A\cell\row}`,
		"{\\rtf1\\ansi\\ansicpg0 \\'93hi\\'94}",
		`{\rtf1\ansi{\pict\pngblip 89504e47}}`,
		`{\rtf1\ansi \u-10179?\u-8704?}`,
		"{\\rtf1\\ansi a\xffb}",
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		out, err := FromBytes(b)
		if err != nil {
			return
		}
		if !utf8.ValidString(out) {
			t.Fatalf("invalid utf8: %q", out)
		}
	})
}
