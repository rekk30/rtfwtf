package rtfwtf

import (
	"strconv"
	"strings"
)

func (p *parser) consumeColorText(b []byte) {
	for _, c := range b {
		if c == ';' {
			p.commitColor()
		}
	}
}

func (p *parser) commitColor() {
	if p.colorR >= 0 && p.colorG >= 0 && p.colorB >= 0 {
		p.colors = append(p.colors, "#"+hex2(p.colorR)+hex2(p.colorG)+hex2(p.colorB))
	} else {
		p.colors = append(p.colors, "")
	}
	p.colorR, p.colorG, p.colorB = -1, -1, -1
}

func hex2(v int) string {
	const h = "0123456789abcdef"
	return string([]byte{h[(v>>4)&15], h[v&15]})
}

func (p *parser) commitFont() {
	if p.fontID < 0 {
		return
	}
	name := strings.TrimSpace(string(p.fontName))
	name = strings.TrimRight(name, ";")
	name = strings.TrimSpace(strings.Trim(name, "{}"))
	if name != "" {
		p.fonts[p.fontID] = fontInfo{name: name}
	}
	p.fontID = -1
	p.fontName = p.fontName[:0]
}

func (p *parser) commitStyle() {
	if p.styleID < 0 {
		return
	}
	name := strings.ToLower(strings.TrimSpace(strings.TrimRight(string(p.styleName), ";")))
	if n := strings.Index(name, "heading "); n >= 0 {
		s := strings.TrimSpace(name[n+len("heading "):])
		if v, err := strconv.Atoi(firstField(s)); err == nil && v >= 1 && v <= 6 {
			p.headings[p.styleID] = v
		}
	} else if strings.Contains(name, "title") {
		p.headings[p.styleID] = 1
	}
	p.styleID = -1
	p.styleName = p.styleName[:0]
}

func firstField(s string) string {
	if i := strings.IndexAny(s, " \t;"); i >= 0 {
		return s[:i]
	}
	return s
}
