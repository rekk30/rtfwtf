package rtfwtf

import (
	"context"
	"errors"

	"github.com/rekk30/rtfwtf/internal/render"
)

func newParser(o options) *parser {
	p := &parser{
		opts:         o,
		stack:        make([]state, 0, 16),
		fonts:        make(map[int]fontInfo, 16),
		colors:       make([]string, 0, 16),
		headings:     make(map[int]int, 16),
		listOrder:    make(map[int]bool, 8),
		listOverride: make(map[int]int, 8),
		st:           &render.State{},
	}
	if len(o.formats) > 1 {
		m := newMultiSink(o.formats, p.st)
		p.sink = m
		p.multi = m
	} else {
		p.sink = newSink(o.format, p.st)
	}
	return p
}

func (p *parser) reset(ctx context.Context, src []byte) {
	p.ctx = ctx
	p.sc = scanner{src: src}
	p.maxDepth = p.opts.limits.MaxDepth
	p.maxGroups = p.opts.limits.MaxGroups
	p.maxImageBytes = p.opts.limits.MaxImageBytes
	p.hasHTML = false
	p.hasMarkdown = false
	for _, f := range p.opts.formats {
		switch f {
		case FormatHTML:
			p.hasHTML = true
		case FormatMarkdown:
			p.hasMarkdown = true
		}
	}
	p.decodePictures = p.opts.imageHandler != nil || p.hasHTML
	p.st.Reset()
	hint := len(src) + len(src)/2
	if p.opts.format == FormatHTML {
		hint = len(src) * 2
	}
	if hint > 8<<20 {
		hint = 8 << 20
	}
	p.sink.Reset(p.st, p.opts.limits.MaxOutputBytes, hint)
	clear(p.stack)
	p.stack = p.stack[:0]
	p.stack = append(p.stack, state{ucSkip: 1, atGroupStart: true})
	clear(p.fonts)
	p.colors = p.colors[:0]
	clear(p.headings)
	clear(p.listOrder)
	clear(p.listOverride)
	p.fontID, p.fontName = -1, p.fontName[:0]
	p.colorR, p.colorG, p.colorB = -1, -1, -1
	p.styleID, p.styleName = -1, p.styleName[:0]
	p.listID, p.listNFC = 0, -1
	p.tableOpen = false
	p.tableClosePending = false
	p.tableWidthUnit, p.tableWidthValue = 0, 0
	p.widthsBuf = p.widthsBuf[:0]
	p.mergesBuf = p.mergesBuf[:0]
	p.row = rowState{}
	p.paraOpen = false
	p.styleOpen = false
	p.curStyle = style{}
	p.listStack = p.listStack[:0]
	clear(p.notes)
	p.notes = p.notes[:0]
	p.link = nil
	p.imageIndex = 0
	p.groups = 0
	p.pendingSurr = 0
	p.cp = nil
	p.malformed = false
}

func (p *parser) run() (Result, error) {
	p.sink.BeginDocument()
	var tk token
	tokens := 0
	for {
		// Poll cancellation periodically so a long parse stops promptly.
		if tokens&1023 == 0 {
			if err := p.ctx.Err(); err != nil {
				return Result{}, err
			}
		}
		tokens++
		p.sc.next(&tk)
		if tk.kind == tokEOF {
			break
		}
		p.consume(&tk)
		if err := p.st.Err(); err != nil {
			return Result{}, p.limitError(err)
		}
	}
	p.finishAll()
	if err := p.st.Err(); err != nil {
		return Result{}, p.limitError(err)
	}
	if (len(p.stack) != 1 || p.malformed) && p.opts.strict {
		return Result{}, ErrMalformed
	}
	var out string
	var outputs map[Format]string
	if p.multi != nil {
		outputs = make(map[Format]string, len(p.multi.formats))
		total := 0
		for i, s := range p.multi.sinks {
			b := s.Bytes()
			str := string(b)
			outputs[p.multi.formats[i]] = str
			total += len(b)
			if p.multi.formats[i] == p.opts.format {
				out = str
			}
		}
		p.st.SetOutputBytes(total)
	} else {
		out = string(p.sink.Bytes())
		p.st.SetOutputBytes(len(out))
	}
	rep := p.st.Report()
	return Result{
		Output:  out,
		Outputs: outputs,
		Format:  p.opts.format,
		Report: Report{
			OutputBytes:   rep.OutputBytes,
			Images:        rep.Images,
			ImagesSkipped: rep.ImagesSkipped,
			Diagnostics:   mapDiagnostics(rep.Diagnostics),
		},
	}, nil
}

func (p *parser) consume(tk *token) {
	switch tk.kind {
	case tokGroupStart:
		if len(p.stack) >= p.maxDepth {
			p.st.Fail(limitError("group depth"))
			return
		}
		p.groups++
		if p.groups > p.maxGroups {
			p.st.Fail(limitError("group count"))
			return
		}
		parent := p.stack[len(p.stack)-1]
		child := parent
		child.atGroupStart = true
		child.starred = false
		p.stack = append(p.stack, child)
	case tokGroupEnd:
		p.endGroup()
	case tokText:
		p.consumeText(tk.text)
	case tokHex:
		p.consumeHex(tk.hex, tk.hexOK)
	case tokControl:
		// A control word or symbol can be the fallback character for a
		// preceding \uN. Consume the skip so it does not eat real text later.
		if st := p.top(); st.skip > 0 {
			st.skip--
		}
		p.consumeControl(tk)
	}
}

func (p *parser) endGroup() {
	if len(p.stack) <= 1 {
		p.malformed = true
		return
	}
	st := &p.stack[len(p.stack)-1]
	if st.ignore {
		p.stack = p.stack[:len(p.stack)-1]
		return
	}
	switch st.dest {
	case destPict:
		if st.pict != nil && st.pict.root {
			p.emitPict(st, st.pict)
		}
	case destFldRslt:
		if st.field != nil && st.field.linkOpen && len(p.stack) == st.field.linkDepth {
			p.sink.EndLink()
			p.clearRunStyle()
			st.field.linkOpen = false
			p.link = nil
		}
	case destFontTbl:
		p.commitFont()
	case destStyleSheet:
		p.commitStyle()
	case destListTable:
		if p.listID > 0 && p.listNFC >= 0 {
			p.listOrder[p.listID] = p.listNFC >= 0 && p.listNFC <= 4
		}
	}
	p.stack = p.stack[:len(p.stack)-1]
}

func (p *parser) top() *state { return &p.stack[len(p.stack)-1] }

// limitError maps the renderer's output-limit sentinel to the public error.
func (p *parser) limitError(err error) error {
	if errors.Is(err, render.ErrLimit) {
		return limitError("output bytes")
	}
	return err
}
