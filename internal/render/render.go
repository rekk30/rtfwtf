// Package render defines the events a parser sends to a serializer, plus the
// shared buffer and report state. Serializers live in subpackages.
package render

import (
	"errors"
	"slices"
)

// BlockKind is the kind of an open text block.
type BlockKind uint8

const (
	BlockParagraph BlockKind = iota
	BlockHeading
	BlockListItem
)

// RunStyle is a fully resolved inline style. The parser resolves font ids and
// colour indexes before emitting it.
type RunStyle struct {
	Bold          bool
	Italic        bool
	Underline     bool
	Strikethrough bool
	Superscript   bool
	Subscript     bool
	FontFamily    string
	FontSizePx    int
	Color         string
	Background    string
}

// CellSpec carries the facts about a finished table cell.
type CellSpec struct {
	Width     int
	Header    bool
	Merge     bool
	TrimBreak bool
}

// TableSpec carries the declared table width. WidthPct is in percent.
type TableSpec struct {
	WidthPx  int
	WidthPct float64
}

// ImageEvent is one embedded image.
type ImageEvent struct {
	Src      string
	Data     []byte
	MIME     string
	Alt      string
	WidthPx  int
	HeightPx int
}

// Sink serialises parser events. Implementations never parse.
type Sink interface {
	Reset(st *State, limit, hint int)
	BeginDocument()
	EndDocument(footnotes [][]byte)
	BeginBlock(kind BlockKind, level int, align byte)
	EndBlock()
	BeginList(ordered bool, level int)
	EndList()
	BeginTable()
	SetTableWidth(spec TableSpec)
	EndTable()
	BeginRow()
	EndCell(spec CellSpec)
	EndRow()
	BeginLink(href string)
	EndLink()
	Style(st *RunStyle)
	Text(b []byte)
	LineBreak()
	Image(ev ImageEvent)
	FootnoteRef(n int)
	Bytes() []byte
	Cap() int
}

// Kind classifies a non-fatal diagnostic. Values mirror the public
// rtfwtf.DiagnosticKind constants.
type Kind uint8

const (
	KindImageSkipped Kind = iota + 1
	KindTableFlattened
	KindTableNoHeader
	KindTableExtraHeader
	KindTableRaggedRow
)

// Diagnostic is one non-fatal note.
type Diagnostic struct {
	Kind    Kind
	Message string
}

const maxDiagnostics = 1000

// Report describes what one conversion produced.
type Report struct {
	OutputBytes   int
	Images        int
	ImagesSkipped int
	Diagnostics   []Diagnostic
}

// ErrLimit is set when an output buffer overflows.
var ErrLimit = errors.New("rtfwtf: output limit")

// State is shared by the parser and its sink.
type State struct {
	report Report
	err    error
}

func (s *State) Reset() { *s = State{} }

func (s *State) Fail(err error) {
	if s.err == nil {
		s.err = err
	}
}

func (s *State) FailLimit() { s.Fail(ErrLimit) }

func (s *State) Err() error { return s.err }

func (s *State) AddDiagnostic(kind Kind, msg string) {
	if len(s.report.Diagnostics) >= maxDiagnostics {
		return
	}
	s.report.Diagnostics = append(s.report.Diagnostics, Diagnostic{Kind: kind, Message: msg})
}

func (s *State) IncImages()        { s.report.Images++ }
func (s *State) IncImagesSkipped() { s.report.ImagesSkipped++ }
func (s *State) SetOutputBytes(n int) {
	s.report.OutputBytes = n
}
func (s *State) Report() Report { return s.report }

// Buffer is a byte buffer with an optional size cap. Once the cap is exceeded
// the buffer becomes sticky-broken and every later write is dropped.
type Buffer struct {
	B      []byte
	Limit  int
	broken bool
	st     *State
}

func (b *Buffer) Reset(st *State, limit, hint int) {
	if limit > 0 && hint > limit {
		hint = limit
	}
	if cap(b.B) < hint {
		b.B = make([]byte, 0, hint)
	} else {
		b.B = b.B[:0]
	}
	b.Limit = limit
	b.broken = false
	b.st = st
}

func (b *Buffer) Add(p []byte) {
	if !b.grow(len(p)) {
		return
	}
	b.B = append(b.B, p...)
}

func (b *Buffer) AddString(s string) {
	if !b.grow(len(s)) {
		return
	}
	b.B = append(b.B, s...)
}

func (b *Buffer) AddByte(c byte) {
	if !b.grow(1) {
		return
	}
	b.B = append(b.B, c)
}

func (b *Buffer) grow(n int) bool {
	if b.broken {
		return false
	}
	if b.Limit > 0 && len(b.B)+n > b.Limit {
		b.broken = true
		if b.st != nil {
			b.st.FailLimit()
		}
		return false
	}
	return true
}

// Reserve makes room for n bytes, enforcing the limit.
func (b *Buffer) Reserve(n int) bool {
	if !b.grow(n) {
		return false
	}
	if cap(b.B)-len(b.B) < n {
		b.B = slices.Grow(b.B, n)
	}
	return true
}

func (b *Buffer) FailLimit() {
	if b.st != nil {
		b.st.FailLimit()
	}
}

// Grow reports whether n bytes can be added within the limit.
func (b *Buffer) Grow(n int) bool { return b.grow(n) }

func (b *Buffer) Bytes() []byte { return b.B }
