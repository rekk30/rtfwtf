package rtfwtf

func (p *parser) finishAll() {
	if p.pendingSurr != 0 {
		p.writeRune(p.pendingSurr, p.top())
		p.pendingSurr = 0
	}
	p.closeLink()
	p.finishPara()
	p.closeLists()
	if p.tableOpen {
		p.finishTable()
	}
	p.clearRunStyle()

	var fns [][]byte
	if len(p.notes) > 0 {
		fns = make([][]byte, len(p.notes))
		for i, fn := range p.notes {
			fns[i] = trimSpaceBytes(fn.text)
		}
	}
	p.sink.EndDocument(fns)
}
