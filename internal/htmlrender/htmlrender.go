// Package htmlrender serialises render events as an HTML fragment.
package htmlrender

import (
	"encoding/base64"
	"strconv"

	"github.com/rekk30/rtfwtf/internal/render"
)

type htmlCell struct {
	start   int
	end     int
	colspan int
	header  bool
	width   int
}

// Sink reproduces the historical HTML output byte for byte. It owns all
// serialisation state: buffers, open tags and inline style transitions.
type Sink struct {
	st    *render.State
	out   render.Buffer
	cell  render.Buffer
	cells []htmlCell

	styleOpen bool
	spanOpen  bool
	cur       render.RunStyle
	blockTag  string
	lists     []bool
	css       []byte

	cellStart int

	rowOpen bool

	tablePending bool
	tableSpec    render.TableSpec

	savedLink     render.RunStyle
	savedLinkOpen bool
	linkOpen      bool
}

func New(st *render.State) *Sink {
	return &Sink{cells: make([]htmlCell, 0, 16)}
}

func (s *Sink) Reset(st *render.State, limit, hint int) {
	s.st = st
	s.out.Reset(st, limit, hint)
	s.cell.Reset(st, limit, hint/8)
	s.cells = s.cells[:0]
	s.cellStart = 0
	s.styleOpen = false
	s.spanOpen = false
	s.cur = render.RunStyle{}
	s.blockTag = ""
	s.lists = s.lists[:0]
	s.rowOpen = false
	s.tablePending = false
	s.tableSpec = render.TableSpec{}
	s.savedLink = render.RunStyle{}
	s.savedLinkOpen = false
	s.linkOpen = false
}

// dst is the buffer for inline content. Block-level writers always target
// out; the parser only opens blocks outside table rows, so bytes never need to
// be reordered between the two buffers.
func (s *Sink) dst() *render.Buffer {
	if s.rowOpen {
		return &s.cell
	}
	return &s.out
}

func (s *Sink) BeginDocument() {}

func (s *Sink) EndDocument(footnotes [][]byte) {
	s.closeStyleInto(&s.out)
	if len(footnotes) == 0 {
		return
	}
	s.out.AddString(`<section class="footnotes"><ol>`)
	for i, fn := range footnotes {
		s.out.AddString(`<li id="fn-`)
		s.out.AddString(strconv.Itoa(i + 1))
		s.out.AddString(`">`)
		appendEscaped(&s.out, fn)
		s.out.AddString(`</li>`)
	}
	s.out.AddString(`</ol></section>`)
}

func (s *Sink) BeginBlock(kind render.BlockKind, level int, align byte) {
	s.closeStyleInto(&s.out)
	switch kind {
	case render.BlockListItem:
		s.blockTag = "li"
		s.out.AddString("<li>")
	case render.BlockHeading:
		n := clampHeading(level)
		s.blockTag = "h" + strconv.Itoa(n)
		if align != 0 && align != 'l' {
			openTag(&s.out, s.blockTag, [][2]string{{"style", "text-align:" + alignName(align)}})
		} else {
			s.out.AddString("<")
			s.out.AddString(s.blockTag)
			s.out.AddString(">")
		}
	default:
		s.blockTag = "p"
		if align != 0 && align != 'l' {
			openTag(&s.out, "p", [][2]string{{"style", "text-align:" + alignName(align)}})
		} else {
			s.out.AddString("<p>")
		}
	}
}

func (s *Sink) EndBlock() {
	if s.blockTag == "" {
		return
	}
	s.closeStyleInto(&s.out)
	s.out.AddString("</")
	s.out.AddString(s.blockTag)
	s.out.AddString(">")
	s.blockTag = ""
}

func (s *Sink) BeginList(ordered bool, level int) {
	s.lists = append(s.lists, ordered)
	if ordered {
		s.out.AddString("<ol>")
		return
	}
	s.out.AddString("<ul>")
}

func (s *Sink) EndList() {
	if len(s.lists) == 0 {
		return
	}
	last := s.lists[len(s.lists)-1]
	s.lists = s.lists[:len(s.lists)-1]
	if last {
		s.out.AddString("</ol>")
		return
	}
	s.out.AddString("</ul>")
}

func (s *Sink) BeginTable() {
	s.tablePending = true
	s.tableSpec = render.TableSpec{}
	s.rowOpen = false
	s.cells = s.cells[:0]
}

func (s *Sink) SetTableWidth(spec render.TableSpec) {
	if s.tablePending {
		s.tableSpec = spec
	}
}

func (s *Sink) flushTable() {
	if !s.tablePending {
		return
	}
	s.tablePending = false
	var attrs [1][2]string
	n := 0
	if s.tableSpec.WidthPct > 0 {
		attrs[0] = [2]string{"width", strconv.FormatFloat(s.tableSpec.WidthPct, 'f', -1, 64) + "%"}
		n = 1
	} else if s.tableSpec.WidthPx > 0 {
		attrs[0] = [2]string{"width", strconv.Itoa(s.tableSpec.WidthPx)}
		n = 1
	}
	openTag(&s.out, "table", attrs[:n])
}

func (s *Sink) EndTable() {
	s.closeStyleInto(&s.out)
	s.flushTable()
	s.out.AddString("</table>")
	s.rowOpen = false
	s.savedLink = render.RunStyle{}
	s.savedLinkOpen = false
	s.linkOpen = false
}

func (s *Sink) BeginRow() {
	s.closeStyleInto(&s.out)
	s.rowOpen = true
	s.cellStart = 0
	s.cell.Reset(s.st, s.cell.Limit, 0)
	s.cells = s.cells[:0]
}

func (s *Sink) EndCell(spec render.CellSpec) {
	s.closeStyleInto(&s.cell)
	end := len(s.cell.B)
	if spec.Merge && len(s.cells) > 0 {
		last := &s.cells[len(s.cells)-1]
		// Merged cells form one visual cell; keep word boundaries between
		// their contents instead of fusing them.
		prevLen := last.end - last.start
		nextLen := end - s.cellStart
		if prevLen > 0 && nextLen > 0 &&
			s.cell.B[last.end-1] != ' ' && s.cell.B[s.cellStart] != ' ' && s.cell.Grow(1) {
			s.cell.B = append(s.cell.B, ' ')
			copy(s.cell.B[last.end+1:], s.cell.B[last.end:len(s.cell.B)-1])
			s.cell.B[last.end] = ' '
			end = len(s.cell.B)
		}
		last.colspan++
		last.end = end
	} else {
		s.cells = append(s.cells, htmlCell{start: s.cellStart, end: end, colspan: 1, header: spec.Header, width: spec.Width})
	}
	s.cellStart = end
}

func (s *Sink) EndRow() {
	if len(s.cells) == 0 {
		s.rowOpen = false
		return
	}
	s.flushTable()
	s.out.AddString("<tr>")
	for _, c := range s.cells {
		tag := "td"
		if c.header {
			tag = "th"
		}
		var attrs [2][2]string
		n := 0
		if c.width > 0 {
			attrs[n] = [2]string{"width", strconv.Itoa(c.width)}
			n++
		}
		if c.colspan > 1 {
			attrs[n] = [2]string{"colspan", strconv.Itoa(c.colspan)}
			n++
		}
		openTag(&s.out, tag, attrs[:n])
		s.out.Add(s.cell.B[c.start:c.end])
		s.out.AddString("</")
		s.out.AddString(tag)
		s.out.AddString(">")
	}
	s.out.AddString("</tr>")
	s.rowOpen = false
	s.cells = s.cells[:0]
	s.cell.Reset(s.st, s.cell.Limit, 0)
}

func (s *Sink) BeginLink(href string) {
	dst := s.dst()
	s.savedLinkOpen = s.styleOpen
	if s.savedLinkOpen {
		s.savedLink = s.cur
		s.closeStyleInto(dst)
	}
	openTag(dst, "a", [][2]string{{"href", href}})
	s.linkOpen = true
}

func (s *Sink) EndLink() {
	dst := s.dst()
	s.closeStyleInto(dst)
	dst.AddString("</a>")
	s.linkOpen = false
	if s.savedLinkOpen {
		s.openStyleInto(dst, s.savedLink)
		s.savedLinkOpen = false
	}
}

func (s *Sink) Style(st *render.RunStyle) {
	dst := s.dst()
	s.closeStyleInto(dst)
	s.openStyleInto(dst, *st)
}

func (s *Sink) Text(b []byte) {
	appendEscaped(s.dst(), b)
}

func (s *Sink) LineBreak() {
	s.dst().AddString("<br>")
}

func (s *Sink) FootnoteRef(n int) {
	dst := s.dst()
	if s.linkOpen {
		// An anchor inside an anchor is invalid; keep the number as text.
		dst.AddString(`<sup>`)
		dst.AddString(strconv.Itoa(n))
		dst.AddString(`</sup>`)
		return
	}
	dst.AddString(`<sup id="fnref-`)
	dst.AddString(strconv.Itoa(n))
	dst.AddString(`"><a href="#fn-`)
	dst.AddString(strconv.Itoa(n))
	dst.AddString(`">`)
	dst.AddString(strconv.Itoa(n))
	dst.AddString(`</a></sup>`)
}

func (s *Sink) Image(ev render.ImageEvent) {
	dst := s.dst()
	if ev.Src != "" {
		writeImageTag(dst, ev.Src, ev.Alt, ev.WidthPx, ev.HeightPx)
		return
	}
	if len(ev.Data) == 0 {
		return
	}
	if !writeImageDataTag(dst, ev.MIME, ev.Data, ev.Alt, ev.WidthPx, ev.HeightPx) {
		dst.FailLimit()
	}
}

func (s *Sink) Bytes() []byte { return s.out.B }

// Cap approximates retained memory. 40 bytes is htmlCell: 4 ints plus a bool
// with padding.
func (s *Sink) Cap() int { return cap(s.out.B) + cap(s.cell.B) + cap(s.cells)*40 }

func (s *Sink) openStyleInto(dst *render.Buffer, st render.RunStyle) {
	s.styleOpen = true
	s.cur = st
	if st.Bold {
		dst.AddString("<strong>")
	}
	if st.Italic {
		dst.AddString("<em>")
	}
	if st.Underline {
		dst.AddString("<u>")
	}
	if st.Strikethrough {
		dst.AddString("<s>")
	}
	if st.Superscript {
		dst.AddString("<sup>")
	} else if st.Subscript {
		dst.AddString("<sub>")
	}
	css := s.css[:0]
	if st.FontFamily != "" {
		css = append(css, "font-family:"...)
		css = appendCSS(css, st.FontFamily)
	}
	if st.FontSizePx > 0 {
		if len(css) > 0 {
			css = append(css, ';')
		}
		css = append(css, "font-size:"...)
		css = strconv.AppendInt(css, int64(st.FontSizePx), 10)
		css = append(css, "px"...)
	}
	if st.Color != "" {
		if len(css) > 0 {
			css = append(css, ';')
		}
		css = append(css, "color:"...)
		css = appendCSS(css, st.Color)
	}
	if st.Background != "" {
		if len(css) > 0 {
			css = append(css, ';')
		}
		css = append(css, "background-color:"...)
		css = appendCSS(css, st.Background)
	}
	if len(css) > 0 {
		dst.AddString(`<span style="`)
		dst.Add(css)
		dst.AddString(`">`)
		s.spanOpen = true
	}
	s.css = css
}

func (s *Sink) closeStyleInto(dst *render.Buffer) {
	if !s.styleOpen {
		return
	}
	if s.spanOpen {
		dst.AddString("</span>")
		s.spanOpen = false
	}
	if s.cur.Superscript {
		dst.AddString("</sup>")
	} else if s.cur.Subscript {
		dst.AddString("</sub>")
	}
	if s.cur.Strikethrough {
		dst.AddString("</s>")
	}
	if s.cur.Underline {
		dst.AddString("</u>")
	}
	if s.cur.Italic {
		dst.AddString("</em>")
	}
	if s.cur.Bold {
		dst.AddString("</strong>")
	}
	s.styleOpen = false
	s.cur = render.RunStyle{}
}

// HTML serialisation helpers: tags, attribute escaping and image tags.

func writeImageTag(dst *render.Buffer, src, alt string, width, height int) {
	dst.AddString(`<img src="`)
	appendAttr(dst, src)
	dst.AddString(`" alt="`)
	appendAttr(dst, alt)
	dst.AddByte('"')
	writeImageSize(dst, width, height)
	dst.AddByte('>')
}

// writeImageDataTag writes an inline data URI without building a temporary
// string, so the payload is copied once. It reports false when the output
// limit would be exceeded.
func writeImageDataTag(dst *render.Buffer, mime string, data []byte, alt string, width, height int) bool {
	enc := base64.StdEncoding.EncodedLen(len(data))
	// The trailing slack covers the width/height attributes and the closing
	// quote/bracket; base64 encoding is sized exactly.
	need := len(`<img src="data:`) + len(mime) + len(`;base64," alt="`) + attrLen(alt) + 2 + 24
	need += enc
	if width > 0 {
		need += len(` width="`) + digitsLen(width)
	}
	if height > 0 {
		need += len(` height="`) + digitsLen(height)
	}
	if !dst.Reserve(need) {
		return false
	}
	dst.B = append(dst.B, `<img src="data:`...)
	dst.B = append(dst.B, mime...)
	dst.B = append(dst.B, `;base64,`...)
	dst.B = base64.StdEncoding.AppendEncode(dst.B, data)
	dst.B = append(dst.B, `" alt="`...)
	dst.B = appendAttrTo(dst.B, alt)
	dst.B = append(dst.B, '"')
	writeImageSize(dst, width, height)
	dst.B = append(dst.B, '>')
	return true
}

func writeImageSize(dst *render.Buffer, width, height int) {
	if width > 0 {
		dst.AddString(` width="`)
		dst.B = strconv.AppendInt(dst.B, int64(width), 10)
		dst.AddByte('"')
	}
	if height > 0 {
		dst.AddString(` height="`)
		dst.B = strconv.AppendInt(dst.B, int64(height), 10)
		dst.AddByte('"')
	}
}

func digitsLen(v int) int {
	n := 1
	for v >= 10 {
		v /= 10
		n++
	}
	return n
}

// attrLen returns the escaped length of s as an attribute value.
func attrLen(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			n += 5
		case '<', '>':
			n += 4
		case '"':
			n += 5
		default:
			n++
		}
	}
	return n
}

// escapeAt returns the HTML entity for b[i], or "" when the byte is plain.
func escapeAt(b []byte, i int) string {
	switch b[i] {
	case '&':
		return "&amp;"
	case '<':
		return "&lt;"
	case '>':
		return "&gt;"
	case '"':
		return "&#34;"
	case 0:
		// NUL is not valid in HTML text; emit a replacement character.
		return "\uFFFD"
	}
	return ""
}

func appendEscaped(dst *render.Buffer, b []byte) {
	// Fast path: reserve the worst case once, then append without per-segment
	// limit checks. Each escaped byte expands to at most five bytes.
	if dst.Limit == 0 || len(b) <= (dst.Limit-len(dst.B))/6 {
		dst.B = appendEscapedDirect(dst.B, b)
		return
	}
	start := 0
	for i := 0; i < len(b); i++ {
		ent := escapeAt(b, i)
		if ent == "" {
			continue
		}
		if start < i {
			dst.Add(b[start:i])
		}
		dst.AddString(ent)
		start = i + 1
	}
	if start < len(b) {
		dst.Add(b[start:])
	}
}

func appendEscapedDirect(dst []byte, b []byte) []byte {
	start := 0
	for i := 0; i < len(b); i++ {
		var ent string
		switch b[i] {
		case '&':
			ent = "&amp;"
		case '<':
			ent = "&lt;"
		case '>':
			ent = "&gt;"
		case '"':
			ent = "&#34;"
		case 0:
			ent = "\uFFFD"
		}
		if ent == "" {
			continue
		}
		if start < i {
			dst = append(dst, b[start:i]...)
		}
		dst = append(dst, ent...)
		start = i + 1
	}
	if start < len(b) {
		dst = append(dst, b[start:]...)
	}
	return dst
}

func appendCSS(dst []byte, s string) []byte {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c == '"' || c == '\'' || c == ';' || c == '{' || c == '}' || c == '<' || c == '>' || c == '\\' {
			continue
		}
		dst = append(dst, c)
	}
	return dst
}

func openTag(dst *render.Buffer, tag string, attrs [][2]string) {
	dst.AddByte('<')
	dst.AddString(tag)
	for _, a := range attrs {
		dst.AddByte(' ')
		dst.AddString(a[0])
		dst.AddString(`="`)
		appendAttr(dst, a[1])
		dst.AddByte('"')
	}
	dst.AddByte('>')
}

func appendAttr(dst *render.Buffer, s string) { dst.B = appendAttrTo(dst.B, s) }

func appendAttrTo(dst []byte, s string) []byte {
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '&':
			dst = append(dst, "&amp;"...)
		case '<':
			dst = append(dst, "&lt;"...)
		case '>':
			dst = append(dst, "&gt;"...)
		case '"':
			dst = append(dst, "&#34;"...)
		default:
			dst = append(dst, c)
		}
	}
	return dst
}

func clampHeading(n int) int {
	if n < 1 {
		return 1
	}
	if n > 6 {
		return 6
	}
	return n
}

func alignName(a byte) string {
	switch a {
	case 'r':
		return "right"
	case 'c':
		return "center"
	case 'j':
		return "justify"
	}
	return "left"
}
