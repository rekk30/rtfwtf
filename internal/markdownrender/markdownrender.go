// Package markdownrender serialises render events as Markdown.
package markdownrender

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rekk30/rtfwtf/internal/render"
)

// mdCell is one buffered table cell, stored as a byte range in the table
// buffer. Ranges avoid one allocation per cell.
type mdLink struct {
	href   string
	active bool
}

type Sink struct {
	st *render.State
	// out is the document buffer.
	out render.Buffer
	// tableBuf holds the raw cell text of the table being built.
	tableBuf  render.Buffer
	cellStart int
	cells     []mdCell
	rows      []mdRow
	row       mdRow

	styleOpen  bool
	cur        render.RunStyle
	pending    render.RunStyle
	hasPending bool

	savedLink     render.RunStyle
	savedLinkOpen bool

	lists []bool
	links []mdLink

	lastKind render.BlockKind
	itemSeen []bool

	lineStart  bool
	indent     int
	leadingNum bool

	rowOpen bool

	pendingSep int
	prefix     []byte
	prefixDone bool

	tableFlattened bool
	rowRagged      bool
}

func New(st *render.State) *Sink {
	return &Sink{st: st}
}

func (s *Sink) Reset(st *render.State, limit, hint int) {
	s.st = st
	s.out.Reset(st, limit, hint)
	s.tableBuf.Reset(st, limit, hint/4)
	s.cellStart = 0
	s.cells = s.cells[:0]
	s.rows = s.rows[:0]
	s.row = mdRow{}
	s.styleOpen = false
	s.cur = render.RunStyle{}
	s.pending = render.RunStyle{}
	s.hasPending = false
	s.savedLink = render.RunStyle{}
	s.savedLinkOpen = false
	s.lists = s.lists[:0]
	s.links = s.links[:0]
	s.lastKind = render.BlockParagraph
	s.itemSeen = s.itemSeen[:0]
	s.rowOpen = false
	s.pendingSep = 0
	s.prefix = s.prefix[:0]
	s.prefixDone = false
	s.lineStart = true
	s.indent = 0
	s.leadingNum = false
	s.tableFlattened = false
	s.rowRagged = false
}

func (s *Sink) dst() *render.Buffer {
	if s.rowOpen {
		return &s.tableBuf
	}
	return &s.out
}

func (s *Sink) BeginDocument() {}

func (s *Sink) EndDocument(footnotes [][]byte) {
	s.closeStyle(&s.out)
	if len(s.out.B) > 0 && s.out.B[len(s.out.B)-1] != '\n' {
		s.out.AddByte('\n')
	}
	if len(footnotes) == 0 {
		return
	}
	s.out.AddByte('\n')
	for i, fn := range footnotes {
		s.out.AddString("[^")
		s.out.AddString(strconv.Itoa(i + 1))
		s.out.AddString("]: ")
		s.lineStart = true
		s.indent = 0
		s.leadingNum = false
		s.appendText(&s.out, fn)
		s.out.AddByte('\n')
	}
}

func (s *Sink) BeginBlock(kind render.BlockKind, level int, align byte) {
	if s.rowOpen {
		return
	}
	s.pendingSep = 2
	s.prefix = s.prefix[:0]
	switch kind {
	case render.BlockHeading:
		n := clampHeading(level)
		s.prefix = append(s.prefix, strings.Repeat("#", n)...)
		s.prefix = append(s.prefix, ' ')
	case render.BlockListItem:
		depth := len(s.lists)
		for len(s.itemSeen) < depth {
			s.itemSeen = append(s.itemSeen, false)
		}
		indent := 0
		for i := 0; i < depth-1 && i < len(s.itemSeen); i++ {
			if !s.itemSeen[i] {
				break
			}
			indent++
		}
		for i := depth - 1; i < len(s.itemSeen); i++ {
			s.itemSeen[i] = false
		}
		if depth > 0 {
			s.itemSeen[depth-1] = true
		}
		if indent == 0 && s.lastKind != render.BlockListItem {
			s.pendingSep = 2
		} else {
			s.pendingSep = 1
		}
		for i := 0; i < indent; i++ {
			s.prefix = append(s.prefix, "    "...)
		}
		ordered := s.lists[depth-1]
		if ordered {
			s.prefix = append(s.prefix, "1. "...)
		} else {
			s.prefix = append(s.prefix, "- "...)
		}
	}
	s.lastKind = kind
	s.prefixDone = false
}

func (s *Sink) EndBlock() {
	if s.rowOpen {
		return
	}
	s.closeStyle(&s.out)
	s.prefix = s.prefix[:0]
}

func (s *Sink) ensureStart() {
	if s.prefixDone {
		return
	}
	if len(s.out.B) > 0 {
		n := s.pendingSep
		if n < 1 {
			n = 1
		}
		trailing := 0
		for i := len(s.out.B) - 1; i >= 0 && s.out.B[i] == '\n'; i-- {
			trailing++
		}
		for ; trailing < n; trailing++ {
			s.out.AddByte('\n')
		}
	}
	s.out.Add(s.prefix)
	s.prefixDone = true
	s.lineStart = true
	s.leadingNum = false
}

func (s *Sink) BeginList(ordered bool, level int) {
	s.lists = append(s.lists, ordered)
}

func (s *Sink) EndList() {
	if len(s.lists) > 0 {
		s.lists = s.lists[:len(s.lists)-1]
	}
	if len(s.itemSeen) > len(s.lists) {
		s.itemSeen = s.itemSeen[:len(s.lists)]
	}
}

func (s *Sink) BeginLink(href string) {
	if len(s.links) > 0 {
		s.links = append(s.links, mdLink{})
		return
	}
	if !s.rowOpen {
		s.ensureStart()
	}
	dst := s.dst()
	s.savedLinkOpen = s.styleOpen
	if s.savedLinkOpen {
		s.savedLink = s.cur
		s.closeStyle(dst)
	}
	dst.AddByte('[')
	if s.savedLinkOpen {
		s.pending = s.savedLink
		s.hasPending = true
	}
	s.links = append(s.links, mdLink{href: href, active: true})
}

func (s *Sink) EndLink() {
	if len(s.links) == 0 {
		return
	}
	// Malformed fields can leave inactive placeholders on the stack. Drop them
	// so the enclosing link still closes.
	l := mdLink{}
	for len(s.links) > 0 {
		l = s.links[len(s.links)-1]
		s.links = s.links[:len(s.links)-1]
		if l.active {
			break
		}
		l = mdLink{}
	}
	if !l.active {
		return
	}
	dst := s.dst()
	s.closeStyle(dst)
	dst.AddByte(']')
	dst.AddByte('(')
	appendMDURL(dst, l.href)
	dst.AddByte(')')
	if s.savedLinkOpen {
		// Reopen lazily so a link at the end of a styled run does not leave an
		// empty pair of markers.
		s.pending = s.savedLink
		s.hasPending = true
		s.savedLinkOpen = false
	}
}

func (s *Sink) Style(st *render.RunStyle) {
	s.pending = *st
	s.hasPending = true
}

func (s *Sink) Text(b []byte) {
	if !s.rowOpen {
		s.ensureStart()
	}
	dst := s.dst()
	if s.hasPending {
		lead := 0
		for lead < len(b) && isMDGap(b[lead]) {
			lead++
		}
		if lead > 0 {
			s.appendText(dst, b[:lead])
			b = b[lead:]
		}
		if len(b) == 0 {
			return
		}
		s.applyStyle(dst, s.pending)
		s.hasPending = false
	}
	s.appendText(dst, b)
}

func (s *Sink) LineBreak() {
	if !s.rowOpen {
		s.ensureStart()
	}
	s.dst().AddString("<br>")
}

func (s *Sink) Image(ev render.ImageEvent) {
	if !s.rowOpen {
		s.ensureStart()
	}
	if ev.Src == "" {
		return
	}
	dst := s.dst()
	dst.AddString("![")
	appendMDEscaped(dst, ev.Alt)
	dst.AddString("](")
	appendMDURL(dst, ev.Src)
	dst.AddByte(')')
}

func (s *Sink) FootnoteRef(n int) {
	if !s.rowOpen {
		s.ensureStart()
	}
	dst := s.dst()
	dst.AddString("[^")
	dst.AddString(strconv.Itoa(n))
	dst.AddByte(']')
}

func (s *Sink) Bytes() []byte {
	if !utf8.Valid(s.out.B) {
		s.out.B = bytes.ToValidUTF8(s.out.B, []byte("\uFFFD"))
	}
	return s.out.B
}

// Cap approximates retained memory. mdCell is 16 bytes, mdRow is 24.
func (s *Sink) Cap() int {
	n := cap(s.out.B) + cap(s.tableBuf.B) + cap(s.cells)*16 + cap(s.rows)*24
	return n
}

const (
	mdBold uint8 = iota + 1
	mdItalic
	mdStrike
	mdSup
	mdSub
)

func mdMarkers(st render.RunStyle, buf *[4]uint8) []uint8 {
	m := buf[:0]
	if st.Bold {
		m = append(m, mdBold)
	}
	if st.Italic {
		m = append(m, mdItalic)
	}
	if st.Strikethrough {
		m = append(m, mdStrike)
	}
	if st.Superscript {
		m = append(m, mdSup)
	} else if st.Subscript {
		m = append(m, mdSub)
	}
	return m
}

func mdOpen(dst *render.Buffer, k uint8) {
	switch k {
	case mdBold:
		dst.AddString("**")
	case mdItalic:
		dst.AddByte('*')
	case mdStrike:
		dst.AddString("~~")
	case mdSup:
		dst.AddString("<sup>")
	case mdSub:
		dst.AddString("<sub>")
	}
}

// applyStyle emits only the marker delta, so nested RTF styles keep valid
// Markdown nesting instead of closing and reopening every marker.
func (s *Sink) applyStyle(dst *render.Buffer, st render.RunStyle) {
	var a, b [4]uint8
	cur := mdMarkers(s.cur, &a)
	next := mdMarkers(st, &b)
	prefix := 0
	for prefix < len(cur) && prefix < len(next) && cur[prefix] == next[prefix] {
		prefix++
	}
	s.closeMarkers(dst, cur[prefix:])
	for i := prefix; i < len(next); i++ {
		mdOpen(dst, next[i])
	}
	s.cur = st
	s.styleOpen = len(next) > 0
}

func (s *Sink) closeStyle(dst *render.Buffer) {
	s.hasPending = false
	s.pending = render.RunStyle{}
	if !s.styleOpen {
		return
	}
	var a [4]uint8
	s.closeMarkers(dst, mdMarkers(s.cur, &a))
	s.styleOpen = false
	s.cur = render.RunStyle{}
}

// closeMarkers writes closing markers in reverse order. A closing marker
// preceded by a space does not close emphasis in CommonMark, so trailing
// spaces are moved after the markers.
func (s *Sink) closeMarkers(dst *render.Buffer, cur []uint8) {
	if len(cur) == 0 {
		return
	}
	var tmp [12]byte
	m := tmp[:0]
	for i := len(cur) - 1; i >= 0; i-- {
		m = mdAppendClose(m, cur[i])
	}
	pos := len(dst.B)
	for pos > 0 && isMDGap(dst.B[pos-1]) {
		pos--
	}
	if !dst.Grow(len(m)) {
		return
	}
	n := len(dst.B)
	dst.B = append(dst.B, make([]byte, len(m))...)
	copy(dst.B[pos+len(m):], dst.B[pos:n])
	copy(dst.B[pos:], m)
}

func mdAppendClose(b []byte, k uint8) []byte {
	switch k {
	case mdBold:
		return append(b, "**"...)
	case mdItalic:
		return append(b, '*')
	case mdStrike:
		return append(b, "~~"...)
	case mdSup:
		return append(b, "</sup>"...)
	case mdSub:
		return append(b, "</sub>"...)
	}
	return b
}

// Table buffering for the Markdown sink: cells are byte ranges in one
// shared buffer, merged cells are flattened at cell end.

type mdCell struct {
	start int
	end   int
}

type mdRow struct {
	header bool
	first  int // index into cells
	last   int
}

// Sink renders parser events as Markdown. Unsupported RTF features are
// dropped: fonts, sizes, colours, underline, alignment and cell widths.
func (s *Sink) BeginTable() {
	// Drop any style state left over from content that was written before the
	// table buffer existed.
	s.closeStyle(&s.tableBuf)
	s.tableBuf.Reset(s.st, s.tableBuf.Limit, 0)
	s.cellStart = 0
	s.cells = s.cells[:0]
	s.rows = s.rows[:0]
	s.row = mdRow{}
	s.pendingSep = 2
	s.prefix = s.prefix[:0]
	s.prefixDone = false
	s.tableFlattened = false
	s.rowRagged = false
}

func (s *Sink) SetTableWidth(spec render.TableSpec) {}

func (s *Sink) BeginRow() {
	s.rowOpen = true
	s.row = mdRow{first: len(s.cells), last: len(s.cells)}
}

func (s *Sink) EndCell(spec render.CellSpec) {
	if spec.TrimBreak {
		for {
			start := len(s.tableBuf.B)
			for start > s.cellStart && isMDGap(s.tableBuf.B[start-1]) {
				start--
			}
			s.tableBuf.B = s.tableBuf.B[:start]
			if !bytes.HasSuffix(s.tableBuf.B[s.cellStart:], mdBreak) {
				break
			}
			s.tableBuf.B = s.tableBuf.B[:len(s.tableBuf.B)-len(mdBreak)]
		}
	}
	s.closeStyle(&s.tableBuf)
	if spec.Header {
		s.row.header = true
	}
	cellLen := len(s.tableBuf.B) - s.cellStart
	switch {
	case spec.Merge && len(s.cells) > s.row.first:
		s.tableFlattened = true
		if cellLen > 0 && s.tableBuf.Grow(1) {
			last := &s.cells[len(s.cells)-1]
			boundary := last.end
			s.tableBuf.B = append(s.tableBuf.B, ' ')
			copy(s.tableBuf.B[boundary+1:], s.tableBuf.B[boundary:len(s.tableBuf.B)-1])
			s.tableBuf.B[boundary] = ' '
			last.end = len(s.tableBuf.B)
		}
	default:
		s.cells = append(s.cells, mdCell{start: s.cellStart, end: len(s.tableBuf.B)})
	}
	s.cellStart = len(s.tableBuf.B)
}

func (s *Sink) EndRow() {
	s.row.last = len(s.cells)
	if s.row.last == s.row.first {
		s.rowOpen = false
		return
	}
	s.rows = append(s.rows, s.row)
	s.rowOpen = false
	s.row = mdRow{}
}

func (s *Sink) EndTable() {
	if s.rowOpen {
		s.EndRow()
	}
	rows := s.rows
	if len(rows) == 0 {
		return
	}
	cols := 0
	for _, r := range rows {
		if n := r.last - r.first; n > cols {
			cols = n
		}
	}
	start := 0
	headerEmpty := !rows[0].header
	var header mdRow
	if !headerEmpty {
		header = rows[0]
		start = 1
	} else {
		s.st.AddDiagnostic(render.KindTableNoHeader, "table has no header row; emitted an empty header row")
	}
	for _, r := range rows {
		if r.last-r.first != cols {
			s.rowRagged = true
			break
		}
	}
	s.ensureStart()
	s.writeRow(header, cols, headerEmpty)
	s.out.AddByte('|')
	for i := 0; i < cols; i++ {
		s.out.AddString(" --- |")
	}
	s.out.AddByte('\n')
	for i := start; i < len(rows); i++ {
		r := rows[i]
		if r.header {
			s.st.AddDiagnostic(render.KindTableExtraHeader, "header row after the first row demoted to a body row")
		}
		s.writeRow(r, cols, false)
	}
	if s.tableFlattened {
		s.st.AddDiagnostic(render.KindTableFlattened, "merged cells flattened into one Markdown cell")
	}
	if s.rowRagged {
		s.st.AddDiagnostic(render.KindTableRaggedRow, "ragged table rows padded with empty cells")
	}
	s.rows = s.rows[:0]
	s.cells = s.cells[:0]
}

// writeRow writes one pipe-table row. empty is true when the row has no header
// cells and should be rendered as blank.
func (s *Sink) writeRow(r mdRow, cols int, empty bool) {
	s.out.AddByte('|')
	for i := 0; i < cols; i++ {
		s.out.AddByte(' ')
		if !empty && r.first+i < r.last {
			c := s.cells[r.first+i]
			s.out.Add(s.tableBuf.B[c.start:c.end])
		}
		s.out.AddString(" |")
	}
	s.out.AddByte('\n')
	s.lineStart = true
}

// Markdown text escaping, link destinations and image targets.

func appendMDURL(dst *render.Buffer, href string) {
	const hex = "0123456789ABCDEF"
	dst.AddByte('<')
	for i := 0; i < len(href); i++ {
		c := href[i]
		switch c {
		case ' ', '\n', '\r':
			dst.AddString("%20")
		case '<':
			dst.AddString("%3C")
		case '>':
			dst.AddString("%3E")
		case '|':
			dst.AddString("%7C")
		case '\\':
			dst.AddString("%5C")
		case '&':
			dst.AddString("&amp;")
		case '"':
			dst.AddString("%22")
		case '\'':
			dst.AddString("%27")
		default:
			if c < 0x20 || c == 0x7f {
				dst.AddByte('%')
				dst.AddByte(hex[c>>4])
				dst.AddByte(hex[c&0x0f])
			} else {
				dst.AddByte(c)
			}
		}
	}
	dst.AddByte('>')
}

func isMDGap(c byte) bool { return c == ' ' || c == '\t' }

// mdSpecial are the bytes that need per-byte handling inside a line. Block
// markers are only special within the first three characters of a line and are
// handled by the per-byte path.
const mdSpecial = "\\`*_[]~<&|\n\r\t\x00"

var mdSpecialSet = func() [256]bool {
	var set [256]bool
	for i := 0; i < len(mdSpecial); i++ {
		set[mdSpecial[i]] = true
	}
	return set
}()

var mdBreak = []byte("<br>")

// appendText escapes text for Markdown. Runs of ordinary characters are copied
// in bulk; only special bytes take the slow path.
func (s *Sink) appendText(dst *render.Buffer, b []byte) {
	inCell := s.rowOpen
	for len(b) > 0 {
		if !s.lineStart && !s.leadingNum {
			i := 0
			for i < len(b) && !mdSpecialSet[b[i]] {
				i++
			}
			if i == len(b) {
				dst.Add(b)
				return
			}
			if i > 0 {
				dst.Add(b[:i])
				b = b[i:]
			}
		}
		c := b[0]
		b = b[1:]
		if c == '\t' {
			c = ' '
		}
		if c == '\n' {
			if inCell {
				dst.AddString("<br>")
				continue
			}
			dst.AddByte('\n')
			s.lineStart = true
			s.indent = 0
			s.leadingNum = false
			continue
		}
		if c == '\r' {
			continue
		}
		if c == 0 {
			dst.AddString("\uFFFD")
			continue
		}
		atStart := s.lineStart
		if s.leadingNum {
			switch c {
			case '.', ')':
				dst.AddByte('\\')
				dst.AddByte(c)
				s.leadingNum = false
				s.lineStart = false
				continue
			case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
				dst.AddByte(c)
				continue
			default:
				s.leadingNum = false
			}
		}
		switch {
		case c == '\\' || c == '`' || c == '*' || c == '_' || c == '[' || c == ']' || c == '~':
			dst.AddByte('\\')
			dst.AddByte(c)
		case c == '<':
			dst.AddString("&lt;")
		case c == '&':
			dst.AddString("&amp;")
		case c == '|':
			if inCell {
				dst.AddByte('\\')
			}
			dst.AddByte(c)
		case atStart && (c == '#' || c == '-' || c == '+' || c == '>'):
			dst.AddByte('\\')
			dst.AddByte(c)
		default:
			dst.AddByte(c)
		}
		if atStart {
			switch {
			case c == ' ':
				s.indent++
				if s.indent == 4 {
					// Four leading spaces would start a code block; an entity
					// keeps the space without indenting.
					dst.B = dst.B[:len(dst.B)-1]
					dst.AddString("&#32;")
					s.lineStart = false
					s.indent = 0
				}
			case c >= '0' && c <= '9':
				s.leadingNum = true
				s.lineStart = false
			default:
				s.lineStart = false
				s.indent = 0
			}
		}
	}
}

func appendMDEscaped(dst *render.Buffer, s string) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' || c == '[' || c == ']' {
			dst.AddByte('\\')
		}
		dst.AddByte(c)
	}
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
