package rtfwtf

import "github.com/rekk30/rtfwtf/internal/render"

func (p *parser) startTable() {
	if p.tableOpen {
		return
	}
	if p.paraOpen {
		p.finishPara()
	}
	p.closeLists()
	p.sink.BeginTable()
	p.tableOpen = true
	p.tableWidthUnit, p.tableWidthValue = 0, 0
	p.row = rowState{}
}

func (p *parser) emitTableWidth() {
	if p.tableWidthValue <= 0 {
		return
	}
	switch p.tableWidthUnit {
	case 1:
		if px := p.tableWidthValue / 15; px > 0 {
			p.sink.SetTableWidth(render.TableSpec{WidthPx: px})
		}
	case 2:
		p.sink.SetTableWidth(render.TableSpec{WidthPct: float64(p.tableWidthValue) / 50})
	}
}

func (p *parser) ensureRow(st *state) {
	if !st.inTable {
		return
	}
	if !p.tableOpen {
		p.startTable()
	}
	if !p.row.open {
		p.startRow()
	}
}

func (p *parser) startRow() {
	if !p.tableOpen {
		p.startTable()
	}
	if p.row.open {
		if !p.row.dirty {
			p.row = rowState{open: true}
			return
		}
		p.finishRow()
	}
	p.row = rowState{open: true, widths: p.widthsBuf[:0], merges: p.mergesBuf[:0]}
	p.sink.BeginRow()
}

func (p *parser) finishCell() {
	if !p.tableOpen {
		p.startTable()
	}
	p.closeLink()
	if !p.row.open {
		p.startRow()
	}

	width := 0
	if p.row.cellIdx < len(p.row.widths) {
		w := p.row.widths[p.row.cellIdx]
		if p.row.cellIdx > 0 {
			w -= p.row.widths[p.row.cellIdx-1]
		}
		if w > 0 {
			width = w / 15
		}
	}
	merge := p.row.cellIdx < len(p.row.merges) && p.row.merges[p.row.cellIdx]
	p.row.cellIdx++
	p.sink.EndCell(render.CellSpec{
		Width:     width,
		Header:    p.row.header,
		Merge:     merge,
		TrimBreak: p.row.paraBreak,
	})
	p.row.cellDirty = false
	p.row.dirty = true
	p.clearRunStyle()
}

func (p *parser) finishRow() {
	if !p.row.open {
		return
	}
	if p.row.cellDirty {
		p.finishCell()
	}
	// Every BeginRow gets an EndRow, including an empty one: the sink skips
	// rows with no cells, but must not be left with a stale open row.
	p.sink.EndRow()
	p.widthsBuf = p.row.widths[:0]
	p.mergesBuf = p.row.merges[:0]
	p.row = rowState{}
}

func (p *parser) finishTable() {
	if !p.tableOpen {
		return
	}
	p.closeLink()
	if p.row.open {
		p.finishRow()
	}
	p.sink.EndTable()
	p.tableOpen = false
	p.row = rowState{}
	p.top().inTable = false
}
