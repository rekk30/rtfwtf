package rtfwtf

import "github.com/rekk30/rtfwtf/internal/render"

func (p *parser) writeVisible(b []byte, st *state) {
	if len(b) == 0 {
		return
	}
	if st.footnote != nil {
		// Tabs, line breaks and symbols must land in the note, not the body.
		p.appendFootnoteBytes(b)
		return
	}
	if p.tableClosePending {
		p.finishTable()
		p.tableClosePending = false
	}
	p.ensureRow(st)
	p.ensurePara(st)
	if p.row.open {
		p.row.dirty = true
		p.row.cellDirty = true
	}
	if !p.styleOpen || p.curStyle != st.style {
		p.curStyle = st.style
		p.styleOpen = true
		p.runStyle = p.resolveStyle(st.style)
		p.sink.Style(&p.runStyle)
	}
	p.sink.Text(b)
}

func (p *parser) markRowDirty() {
	if p.row.open {
		p.row.dirty = true
		p.row.cellDirty = true
	}
}

func (p *parser) clearRunStyle() {
	p.styleOpen = false
	p.curStyle = style{}
}

// closeLink closes a hyperlink that would otherwise cross a block or cell
// boundary. RTF links are inline; unbalanced tags are never emitted.
func (p *parser) closeLink() {
	if p.link == nil {
		return
	}
	p.sink.EndLink()
	p.link.linkOpen = false
	p.link = nil
	p.clearRunStyle()
}

// lineBreakInRow emits a line break inside an open table row.
func (p *parser) lineBreakInRow() {
	p.markRowDirty()
	p.sink.LineBreak()
}

func (p *parser) ensurePara(st *state) {
	if st.inTable || p.row.open {
		return
	}
	if p.paraOpen {
		return
	}
	if p.tableOpen {
		p.finishTable()
	}
	p.closeLink()
	if st.list {
		p.ensureList(st.listLevel, st.listOrdered)
		p.sink.BeginBlock(render.BlockListItem, st.listLevel, 0)
	} else {
		p.closeLists()
		if st.heading >= 1 && st.heading <= 6 {
			p.sink.BeginBlock(render.BlockHeading, st.heading, st.align)
		} else {
			p.sink.BeginBlock(render.BlockParagraph, 0, st.align)
		}
	}
	p.paraOpen = true
	p.clearRunStyle()
}

func (p *parser) finishPara() {
	if !p.paraOpen {
		return
	}
	p.closeLink()
	p.sink.EndBlock()
	p.paraOpen = false
	p.clearRunStyle()
}

// resolveStyle turns parser style ids into values sinks can use directly.
func (p *parser) resolveStyle(s style) render.RunStyle {
	rs := render.RunStyle{
		Bold:          s.bold,
		Italic:        s.italic,
		Underline:     s.under,
		Strikethrough: s.strike,
		Superscript:   s.sup,
		Subscript:     s.sub,
	}
	if fam := p.fonts[s.font].name; fam != "" {
		rs.FontFamily = fam
	}
	if s.size > 0 {
		if px := (s.size*2 + 1) / 3; px > 0 {
			rs.FontSizePx = px
		}
	}
	rs.Color = p.colorAt(s.fg)
	rs.Background = p.colorAt(s.bg)
	return rs
}

func (p *parser) colorAt(i int) string {
	if i <= 0 || i >= len(p.colors) {
		return ""
	}
	return p.colors[i]
}

func clamp8(v int) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}
