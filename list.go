package rtfwtf

func (p *parser) ensureList(level int, ordered bool) {
	if level < 0 {
		level = 0
	}
	if level > maxListLevel {
		level = maxListLevel
	}
	for len(p.listStack) > level+1 {
		p.closeListTop()
	}
	for len(p.listStack) < level+1 {
		p.sink.BeginList(ordered, len(p.listStack))
		p.listStack = append(p.listStack, ordered)
	}
	if p.listStack[len(p.listStack)-1] != ordered {
		p.closeListTop()
		p.sink.BeginList(ordered, len(p.listStack))
		p.listStack = append(p.listStack, ordered)
	}
}

func (p *parser) closeListTop() {
	if len(p.listStack) == 0 {
		return
	}
	p.sink.EndList()
	p.listStack = p.listStack[:len(p.listStack)-1]
}

func (p *parser) closeLists() {
	for len(p.listStack) > 0 {
		p.closeListTop()
	}
}
