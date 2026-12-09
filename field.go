package rtfwtf

import (
	"strings"
	"unicode/utf8"
)

func (p *parser) openFieldLink(st *state) {
	if st.field == nil {
		return
	}
	instr := strings.TrimSpace(string(st.field.instr))
	u := hyperlinkTarget(instr)
	if u == "" {
		return
	}
	if !utf8.ValidString(u) {
		u = string(p.decodeText([]byte(u)))
	}
	if st.footnote != nil {
		// Links inside footnotes are not representable; keep the label text.
		return
	}
	if p.link != nil {
		// Nested fields would emit invalid nested anchors.
		return
	}
	p.ensurePara(st)
	p.ensureRow(st)
	p.markRowDirty()
	p.sink.BeginLink(u)
	st.field.linkOpen = true
	st.field.linkDepth = len(p.stack)
	p.link = st.field
}

func hyperlinkTarget(instr string) string {
	// Case-insensitive matching must preserve byte offsets: strings.ToUpper
	// can change length on invalid UTF-8 and panic when used as an index into
	// the original instruction.
	i := indexFoldASCII(instr, "hyperlink")
	if i < 0 {
		return ""
	}
	rest := strings.TrimSpace(instr[i+len("hyperlink"):])
	if rest == "" {
		return ""
	}
	if rest[0] == '\\' {
		// \l "bookmark" form
		q := quoted(rest)
		if q != "" {
			return "#" + q
		}
		return ""
	}
	u := quoted(rest)
	if u == "" {
		f := strings.Fields(rest)
		if len(f) == 0 {
			return ""
		}
		u = f[0]
	}
	// Word writes a bookmark target as HYPERLINK "url" \l "fragment".
	if i := lastIndexFoldASCII(rest, `\l`); i >= 0 {
		if frag := quoted(rest[i:]); frag != "" {
			u += "#" + frag
		}
	}
	return safeURL(u)
}

func indexFoldASCII(s, sub string) int {
	if len(sub) == 0 || len(s) < len(sub) {
		return -1
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if equalFoldASCII(s[i:i+len(sub)], sub) {
			return i
		}
	}
	return -1
}

func lastIndexFoldASCII(s, sub string) int {
	if len(sub) == 0 || len(s) < len(sub) {
		return -1
	}
	for i := len(s) - len(sub); i >= 0; i-- {
		if equalFoldASCII(s[i:i+len(sub)], sub) {
			return i
		}
	}
	return -1
}

func equalFoldASCII(a, b string) bool {
	for i := 0; i < len(b); i++ {
		c := a[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != b[i] {
			return false
		}
	}
	return true
}

func quoted(s string) string {
	i := strings.IndexByte(s, '"')
	if i < 0 {
		return ""
	}
	j := strings.IndexByte(s[i+1:], '"')
	if j < 0 {
		return ""
	}
	return s[i+1 : i+1+j]
}

func safeURL(u string) string {
	u = strings.TrimSpace(u)
	if u == "" {
		return ""
	}
	l := strings.ToLower(u)
	if strings.HasPrefix(l, "javascript:") || strings.HasPrefix(l, "vbscript:") ||
		strings.HasPrefix(l, "data:") {
		return ""
	}
	if strings.HasPrefix(u, "#") || strings.HasPrefix(u, "/") {
		return u
	}
	i := strings.Index(u, ":")
	if i < 0 {
		return u
	}
	switch strings.ToLower(u[:i]) {
	case "http", "https", "mailto", "tel", "url", "swap":
		return u
	}
	return ""
}
