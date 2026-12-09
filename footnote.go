package rtfwtf

func (p *parser) startFootnoteRef(n int) {
	st := p.top()
	p.ensurePara(st)
	p.ensureRow(st)
	p.markRowDirty()
	p.sink.FootnoteRef(n)
}

func (p *parser) appendFootnoteBytes(b []byte) {
	if len(p.stack) == 0 {
		return
	}
	st := p.top()
	if st.footnote == nil {
		return
	}
	st.footnote.text = append(st.footnote.text, b...)
}

// trimSpaceBytes trims ASCII space from both ends without allocating.
func trimSpaceBytes(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t' || b[0] == '\n' || b[0] == '\r') {
		b = b[1:]
	}
	for len(b) > 0 {
		c := b[len(b)-1]
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			break
		}
		b = b[:len(b)-1]
	}
	return b
}

// newFootnote registers a note and emits its reference. Notes are ordered by
// reference number, not by group close order, so nested notes stay aligned.
func (p *parser) newFootnote() *footnoteState {
	fn := &footnoteState{num: len(p.notes) + 1}
	p.notes = append(p.notes, fn)
	return fn
}
