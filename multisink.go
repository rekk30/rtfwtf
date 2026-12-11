package rtfwtf

import (
	"github.com/rekk30/rtfwtf/internal/htmlrender"
	"github.com/rekk30/rtfwtf/internal/markdownrender"
	"github.com/rekk30/rtfwtf/internal/render"
)

// multiSink fans one parser event out to every requested renderer. Each sink
// owns its buffers; the parser emits events once.
type multiSink struct {
	sinks   []render.Sink
	formats []Format
}

func newMultiSink(formats []Format, st *render.State) *multiSink {
	m := &multiSink{formats: append([]Format(nil), formats...)}
	m.sinks = make([]render.Sink, 0, len(formats))
	for _, f := range formats {
		m.sinks = append(m.sinks, newSink(f, st))
	}
	return m
}

func newSink(f Format, st *render.State) render.Sink {
	switch f {
	case FormatMarkdown:
		return markdownrender.New(st)
	default:
		return htmlrender.New(st)
	}
}

func (m *multiSink) Reset(st *render.State, limit, hint int) {
	for _, s := range m.sinks {
		s.Reset(st, limit, hint)
	}
}

func (m *multiSink) BeginDocument() {
	for _, s := range m.sinks {
		s.BeginDocument()
	}
}

func (m *multiSink) EndDocument(footnotes [][]byte) {
	for _, s := range m.sinks {
		s.EndDocument(footnotes)
	}
}

func (m *multiSink) BeginBlock(kind render.BlockKind, level int, align byte) {
	for _, s := range m.sinks {
		s.BeginBlock(kind, level, align)
	}
}

func (m *multiSink) EndBlock() {
	for _, s := range m.sinks {
		s.EndBlock()
	}
}

func (m *multiSink) BeginList(ordered bool, level int) {
	for _, s := range m.sinks {
		s.BeginList(ordered, level)
	}
}

func (m *multiSink) EndList() {
	for _, s := range m.sinks {
		s.EndList()
	}
}

func (m *multiSink) BeginTable() {
	for _, s := range m.sinks {
		s.BeginTable()
	}
}

func (m *multiSink) SetTableWidth(spec render.TableSpec) {
	for _, s := range m.sinks {
		s.SetTableWidth(spec)
	}
}

func (m *multiSink) EndTable() {
	for _, s := range m.sinks {
		s.EndTable()
	}
}

func (m *multiSink) BeginRow() {
	for _, s := range m.sinks {
		s.BeginRow()
	}
}

func (m *multiSink) EndCell(spec render.CellSpec) {
	for _, s := range m.sinks {
		s.EndCell(spec)
	}
}

func (m *multiSink) EndRow() {
	for _, s := range m.sinks {
		s.EndRow()
	}
}

func (m *multiSink) BeginLink(href string) {
	for _, s := range m.sinks {
		s.BeginLink(href)
	}
}

func (m *multiSink) EndLink() {
	for _, s := range m.sinks {
		s.EndLink()
	}
}

func (m *multiSink) Style(st *render.RunStyle) {
	for _, s := range m.sinks {
		s.Style(st)
	}
}

func (m *multiSink) Text(b []byte) {
	for _, s := range m.sinks {
		s.Text(b)
	}
}

func (m *multiSink) LineBreak() {
	for _, s := range m.sinks {
		s.LineBreak()
	}
}

func (m *multiSink) Image(ev render.ImageEvent) {
	for _, s := range m.sinks {
		s.Image(ev)
	}
}

func (m *multiSink) FootnoteRef(n int) {
	for _, s := range m.sinks {
		s.FootnoteRef(n)
	}
}

func (m *multiSink) Bytes() []byte { return m.sinks[0].Bytes() }

func (m *multiSink) Cap() int {
	n := 0
	for _, s := range m.sinks {
		n += s.Cap()
	}
	return n
}
