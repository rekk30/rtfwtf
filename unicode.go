package rtfwtf

import (
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

func (p *parser) writeUnicode(n int, st *state) {
	r := rune(n) //nolint:gosec // checked and clamped below
	if r < 0 {
		r += 0x10000
	}
	if r < 0 || r > utf8.MaxRune {
		r = utf8.RuneError
	}
	if r >= 0xD800 && r <= 0xDBFF {
		if p.pendingSurr != 0 {
			p.writeRune(p.pendingSurr, st)
		}
		p.pendingSurr = r
		st.skip = st.ucSkip
		return
	}
	if r >= 0xDC00 && r <= 0xDFFF && p.pendingSurr >= 0xD800 && p.pendingSurr <= 0xDBFF {
		r = 0x10000 + (p.pendingSurr-0xD800)<<10 + (r - 0xDC00)
		p.pendingSurr = 0
	} else if p.pendingSurr != 0 {
		p.writeRune(p.pendingSurr, st)
		p.pendingSurr = 0
	}
	p.writeRune(r, st)
	st.skip = st.ucSkip
}

func (p *parser) writeRune(r rune, st *state) {
	n := utf8.EncodeRune(p.runeBuf[:], r)
	if st.dest == destFldInst && st.field != nil {
		st.field.instr = append(st.field.instr, p.runeBuf[:n]...)
		return
	}
	if st.footnote != nil {
		st.footnote.text = append(st.footnote.text, p.runeBuf[:n]...)
		return
	}
	p.writeVisible(p.runeBuf[:n], st)
}

func skipRunes(b []byte, skip *int) []byte {
	for len(b) > 0 && *skip > 0 {
		_, n := utf8.DecodeRune(b)
		if n <= 0 {
			n = 1
		}
		b = b[n:]
		*skip--
	}
	return b
}

func (p *parser) decodeByte(b byte) rune {
	if p.cp == nil {
		p.cp = cpWindows1252
	}
	return p.cp.DecodeByte(b)
}

// decodeText follows the RTF rule that raw bytes above ASCII use the document
// code page. Valid UTF-8 is passed through unchanged, so producers that emit
// UTF-8 text keep working.
func (p *parser) decodeText(b []byte) []byte {
	if utf8.Valid(b) {
		return b
	}
	out := make([]byte, 0, len(b)+len(b)/4)
	for _, c := range b {
		if c < utf8.RuneSelf {
			out = append(out, c)
			continue
		}
		out = utf8.AppendRune(out, p.decodeByte(c))
	}
	return out
}

var cpWindows1252 = charmap.Windows1252

func (p *parser) setCodePage(n int) {
	switch n {
	case 437:
		p.cp = charmap.CodePage437
	case 850:
		p.cp = charmap.CodePage850
	case 852:
		p.cp = charmap.CodePage852
	case 860:
		p.cp = charmap.CodePage860
	case 862:
		p.cp = charmap.CodePage862
	case 863:
		p.cp = charmap.CodePage863
	case 865:
		p.cp = charmap.CodePage865
	case 866:
		p.cp = charmap.CodePage866
	case 1250:
		p.cp = charmap.Windows1250
	case 1251:
		p.cp = charmap.Windows1251
	case 1252:
		p.cp = charmap.Windows1252
	case 1253:
		p.cp = charmap.Windows1253
	case 1254:
		p.cp = charmap.Windows1254
	case 1255:
		p.cp = charmap.Windows1255
	case 1256:
		p.cp = charmap.Windows1256
	case 1257:
		p.cp = charmap.Windows1257
	case 1258:
		p.cp = charmap.Windows1258
	default:
		p.cp = cpWindows1252
	}
}
