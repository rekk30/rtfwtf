package rtfwtf

import (
	"strconv"
	"unicode/utf8"
)

// Package-level byte literals keep hot paths allocation-free: a slice of a
// stack array escapes when it is passed through the sink interface.
var (
	byteTab      = []byte("\t")
	byteBullet   = []byte("\u2022")
	byteEmdash   = []byte("\u2014")
	byteEndash   = []byte("\u2013")
	byteLquote   = []byte("\u2018")
	byteRquote   = []byte("\u2019")
	byteLdquote  = []byte("\u201C")
	byteRdquote  = []byte("\u201D")
	byteEnspace  = []byte("\u2002")
	byteEmspace  = []byte("\u2003")
	byteQmspace  = []byte("\u2005")
	byteNbsp     = []byte("\u00a0")
	byteNbhyph   = []byte("\u2011")
	byteSofthyph = []byte("\u00ad")
	byteSemi     = []byte(";")
	byteSpace    = []byte(" ")
)

func (p *parser) consumeControl(tk *token) {
	st := p.top()
	if tk.sym != 0 {
		p.consumeSymbol(tk.sym, st)
		return
	}
	id := lookupWord(tk.text)
	groupStart := st.atGroupStart
	if groupStart {
		st.atGroupStart = false
		p.startDestination(id, st)
		if st.ignore {
			return
		}
	}
	if groupStart && id == wFootnote {
		// startDestination already registered the note.
		return
	}
	if tk.bin != nil {
		if st.pict != nil {
			p.appendPictureBytes(st.pict, tk.bin)
		}
		return
	}
	if p.handleSpecialDest(id, tk, st) {
		return
	}
	if st.dest == destFldInst && st.field != nil && id != wFldinst {
		st.field.instr = append(st.field.instr, '\\')
		st.field.instr = append(st.field.instr, tk.text...)
		if tk.hasArg {
			st.field.instr = strconv.AppendInt(st.field.instr, int64(tk.arg), 10)
		}
		return
	}
	switch id {
	case wAnsicpg:
		if tk.hasArg {
			// handled on demand by decodeByte; stored on the parser via charset
			p.setCodePage(tk.arg)
		}
	case wUc:
		if tk.hasArg {
			st.ucSkip = tk.arg
			if st.ucSkip < 0 {
				st.ucSkip = 0
			}
		}
	case wU:
		if tk.hasArg {
			p.writeUnicode(tk.arg, st)
		}
	case wPar:
		if p.tableClosePending {
			p.finishTable()
			p.tableClosePending = false
		}
		switch {
		case st.footnote != nil:
			p.appendFootnoteBytes(byteSpace)
		case st.inTable || p.row.open:
			p.ensureRow(st)
			p.lineBreakInRow()
			p.row.paraBreak = true
		default:
			p.finishPara()
		}
	case wLine:
		if st.inTable || p.row.open {
			p.ensureRow(st)
			p.lineBreakInRow()
			p.row.paraBreak = false
		} else if p.paraOpen {
			p.sink.LineBreak()
		}
	case wTab:
		p.writeVisible(byteTab, st)
	case wB:
		st.bold = !tk.hasArg || tk.arg != 0
	case wI:
		st.italic = !tk.hasArg || tk.arg != 0
	case wUl:
		st.under = !tk.hasArg || tk.arg != 0
	case wUlnone:
		st.under = false
	case wStrike, wStriked:
		st.strike = !tk.hasArg || tk.arg != 0
	case wSuper:
		st.sup, st.sub = true, false
	case wSub:
		st.sub, st.sup = true, false
	case wNosupersub:
		st.sup, st.sub = false, false
	case wCf:
		st.fg = 0
		if tk.hasArg && tk.arg > 0 {
			st.fg = tk.arg
		}
	case wHighlight, wCb:
		st.bg = 0
		if tk.hasArg && tk.arg > 0 {
			st.bg = tk.arg
		}
	case wFs:
		if tk.hasArg {
			switch {
			case tk.arg < 0:
				st.size = 0
			case tk.arg > 1000:
				st.size = 1000
			default:
				st.size = tk.arg
			}
		}
	case wF:
		if tk.hasArg {
			st.font = tk.arg
		}
	case wQl:
		st.align = 'l'
	case wQr:
		st.align = 'r'
	case wQc:
		st.align = 'c'
	case wQj:
		st.align = 'j'
	case wPard:
		if p.tableOpen && !p.row.open {
			p.tableClosePending = true
		}
		if p.paraOpen && !st.inTable {
			p.finishPara()
		}
		st.align, st.heading, st.list, st.listLevel, st.listOrdered = 0, 0, false, 0, false
	case wPlain:
		st.bold, st.italic, st.under, st.strike = false, false, false, false
		st.sup, st.sub = false, false
		st.fg, st.bg, st.size, st.font = 0, 0, 0, 0
	case wOutlinelevel:
		if tk.hasArg {
			n := tk.arg + 1
			if n < 1 {
				n = 1
			}
			if n > 6 {
				n = 6
			}
			st.heading = n
		}
	case wS:
		if tk.hasArg {
			if n, ok := p.headings[tk.arg]; ok {
				st.heading = n
			}
		}
	case wLs:
		st.list = true
		if tk.hasArg {
			id := tk.arg
			if ov, ok := p.listOverride[id]; ok {
				id = ov
			}
			if o, ok := p.listOrder[id]; ok {
				st.listOrdered = o
			}
		}
	case wIlvl:
		st.list = true
		if tk.hasArg && tk.arg >= 0 {
			st.listLevel = tk.arg
			if st.listLevel > maxListLevel {
				st.listLevel = maxListLevel
			}
		}
	case wLevelnfc:
		if tk.hasArg {
			switch {
			case tk.arg >= 0 && tk.arg <= 4:
				st.listOrdered = true
			case tk.arg == 23:
				st.listOrdered = false
			}
		}
	case wPnlvlbody:
		st.list, st.listOrdered = true, true
	case wPnlvlblt:
		st.list, st.listOrdered = true, false
	case wTrowd:
		if st.itap > 1 {
			break
		}
		p.tableClosePending = false
		p.startRow()
	case wTrhdr:
		p.row.header = true
	case wTrftsWidth:
		if tk.hasArg && st.itap <= 1 {
			p.tableWidthUnit = tk.arg
			p.emitTableWidth()
		}
	case wTrwWidth:
		if tk.hasArg && st.itap <= 1 {
			p.tableWidthValue = tk.arg
			p.emitTableWidth()
		}
	case wIntbl:
		if st.itap > 1 {
			st.inTable = true
			break
		}
		p.tableClosePending = false
		if !p.tableOpen {
			p.startTable()
		}
		st.inTable = true
	case wClmrg:
		if p.row.open && st.itap <= 1 {
			p.row.mergeNext = true
		}
	case wCellx:
		if tk.hasArg && p.row.open && st.itap <= 1 {
			p.row.widths = append(p.row.widths, tk.arg)
			p.row.merges = append(p.row.merges, p.row.mergeNext)
			p.row.mergeNext = false
		}
	case wCell, wNestcell:
		if st.itap > 1 {
			// Nested tables collapse into the outer cell; keep their cell
			// contents from fusing into one word.
			p.writeVisible(byteSpace, st)
			break
		}
		p.tableClosePending = false
		p.finishCell()
	case wRow, wNestrow:
		if st.itap > 1 {
			p.writeVisible(byteSpace, st)
			break
		}
		p.tableClosePending = false
		p.finishRow()
	case wPngblip:
		if st.pict != nil {
			st.pict.format = ImagePNG
		}
	case wJpegblip:
		if st.pict != nil {
			st.pict.format = ImageJPEG
		}
	case wDibitmap:
		if st.pict != nil {
			st.pict.format = ImageDIB
		}
	case wWmetafile:
		if st.pict != nil {
			st.pict.format = ImageWMF
		}
	case wEmfblip:
		if st.pict != nil {
			st.pict.format = ImageEMF
		}
	case wPicwgoal:
		if st.pict != nil && tk.hasArg {
			st.pict.width = tk.arg
		}
	case wPichgoal:
		if st.pict != nil && tk.hasArg {
			st.pict.height = tk.arg
		}
	case wPicw:
		if st.pict != nil && tk.hasArg {
			st.pict.srcWidth = tk.arg
		}
	case wPich:
		if st.pict != nil && tk.hasArg {
			st.pict.srcHeight = tk.arg
		}
	case wBullet:
		p.writeVisible(byteBullet, st)
	case wEmdash:
		p.writeVisible(byteEmdash, st)
	case wEndash:
		p.writeVisible(byteEndash, st)
	case wLquote:
		p.writeVisible(byteLquote, st)
	case wRquote:
		p.writeVisible(byteRquote, st)
	case wLdblquote:
		p.writeVisible(byteLdquote, st)
	case wRdblquote:
		p.writeVisible(byteRdquote, st)
	case wEnspace:
		p.writeVisible(byteEnspace, st)
	case wEmspace:
		p.writeVisible(byteEmspace, st)
	case wQmspace:
		p.writeVisible(byteQmspace, st)
	case wSect, wPage:
		p.finishPara()
	case wItap:
		if tk.hasArg {
			level := tk.arg
			if level < 0 {
				level = 0
			}
			st.itap = level
			switch {
			case level > 1:
				st.inTable = true
			case level == 1:
				st.inTable = true
				if !p.tableOpen {
					p.startTable()
				}
			default:
				if p.tableOpen {
					p.finishTable()
				}
				st.inTable = false
			}
		}
	case wListid:
		if tk.hasArg {
			p.listID = tk.arg
			p.listNFC = -1
		}
	case wLevelstartat:
		// start numbers are not represented in the HTML model; ignored.
	case wRed:
		if tk.hasArg {
			p.colorR = clamp8(tk.arg)
		}
	case wGreen:
		if tk.hasArg {
			p.colorG = clamp8(tk.arg)
		}
	case wBlue:
		if tk.hasArg {
			p.colorB = clamp8(tk.arg)
		}
	case wPict:
		// handled at group start when possible; also accept a bare \pict.
		if st.dest == destNone || st.dest == destPict {
			st.pict = &pictState{format: ImageUnknown, root: true}
			st.dest = destPict
		}
	case wFootnote:
		// A second \footnote in the same group starts a new note; text after
		// it belongs to that note.
		st.footnote = p.newFootnote()
		st.dest = destFootnote
		p.startFootnoteRef(st.footnote.num)
	default:
		// Unknown control words are ignored; their group is not dropped unless
		// it was explicitly starred (handled in startDestination).
	}
}

func (p *parser) handleSpecialDest(id uint16, tk *token, st *state) bool {
	switch st.dest {
	case destFontTbl:
		if id == wF && tk.hasArg {
			p.fontID = tk.arg
			p.fontName = p.fontName[:0]
		}
		return true
	case destColorTbl:
		switch id {
		case wRed, wGreen, wBlue:
			return false
		}
		return true
	case destStyleSheet:
		if id == wS && tk.hasArg {
			p.styleID = tk.arg
			p.styleName = p.styleName[:0]
		}
		return true
	case destListTable:
		switch id {
		case wListid:
			if tk.hasArg {
				nfc := p.listNFC
				p.listID = tk.arg
				if tk.arg > 0 && nfc >= 0 {
					p.listOrder[tk.arg] = nfc >= 0 && nfc <= 4
				}
				p.listNFC = -1
			}
		case wLevelnfc:
			if tk.hasArg {
				p.listNFC = tk.arg
				if p.listID > 0 {
					p.listOrder[p.listID] = tk.arg >= 0 && tk.arg <= 4
				}
			}
		}
		return true
	case destListOverride:
		switch id {
		case wListid:
			if tk.hasArg {
				p.listID = tk.arg
			}
		case wLs:
			if tk.hasArg && p.listID >= 0 {
				p.listOverride[tk.arg] = p.listID
			}
		}
		return true
	case destListText, destIgnore:
		return true
	}
	return false
}

func (p *parser) consumeSymbol(sym byte, st *state) {
	if st.dest == destFldInst && st.field != nil {
		st.field.instr = append(st.field.instr, '\\', sym)
		return
	}
	if st.ignore {
		return
	}
	switch st.dest {
	case destFontTbl, destColorTbl, destStyleSheet, destListTable, destListOverride, destListText, destPict:
		return
	}
	switch sym {
	case '*':
		if st.atGroupStart {
			st.starred = true
			st.atGroupStart = true
			return
		}
	case '~':
		p.writeVisible(byteNbsp, st)
	case '_':
		p.writeVisible(byteNbhyph, st)
	case '-':
		p.writeVisible(byteSofthyph, st)
	case '{', '}', '\\':
		p.runeBuf[0] = sym
		p.writeVisible(p.runeBuf[:1], st)
	case ';':
		if st.dest == destColorTbl {
			p.commitColor()
		} else {
			p.writeVisible(byteSemi, st)
		}
	}
	st.atGroupStart = false
}

func (p *parser) consumeText(b []byte) {
	st := p.top()
	if st.skip > 0 {
		b = skipRunes(b, &st.skip)
		if len(b) == 0 {
			return
		}
	}
	if st.ignore {
		return
	}
	st.atGroupStart = false
	if st.pict != nil {
		p.appendHex(st.pict, b)
		return
	}
	switch st.dest {
	case destColorTbl:
		p.consumeColorText(b)
		return
	case destFontTbl:
		p.fontName = append(p.fontName, p.decodeText(b)...)
		return
	case destStyleSheet:
		p.styleName = append(p.styleName, b...)
		return
	case destFldInst:
		if st.field != nil {
			st.field.instr = append(st.field.instr, b...)
		}
		return
	case destFootnote:
		p.appendFootnoteBytes(p.decodeText(b))
		return
	case destListTable, destListOverride, destListText, destIgnore:
		return
	case destField:
		return
	}
	p.writeVisible(p.decodeText(b), st)
}

func (p *parser) consumeHex(h byte, ok bool) {
	st := p.top()
	if st.skip > 0 {
		st.skip--
		return
	}
	if st.ignore {
		return
	}
	switch st.dest {
	case destFontTbl, destColorTbl, destStyleSheet, destListTable, destListOverride, destListText, destIgnore:
		return
	}
	if st.pict != nil {
		if ok {
			p.appendHexByte(st.pict, h)
		}
		return
	}
	if !ok {
		p.writeRune(utf8.RuneError, st)
		return
	}
	r := p.decodeByte(h)
	n := utf8.EncodeRune(p.runeBuf[:], r)
	if st.dest == destFldInst && st.field != nil {
		st.field.instr = append(st.field.instr, p.runeBuf[:n]...)
		return
	}
	if st.footnote != nil {
		st.footnote.text = append(st.footnote.text, p.runeBuf[:n]...)
		return
	}
	p.writeVisible(p.runeBuf[:n], st)
}

func (p *parser) startDestination(id uint16, st *state) {
	if st.ignore {
		return
	}
	if st.starred {
		switch id {
		case wPict, wField, wFldinst, wFldrslt, wFonttbl, wColortbl, wStylesheet, wListtable, wListoverridetable, wFootnote, wShppict, wNonshppict:
			// handled below
		default:
			st.ignore = true
			st.dest = destIgnore
			return
		}
	}
	switch id {
	case wFonttbl:
		st.dest = destFontTbl
		p.fontID = -1
		p.fontName = p.fontName[:0]
	case wColortbl:
		st.dest = destColorTbl
		p.colorR, p.colorG, p.colorB = -1, -1, -1
	case wStylesheet:
		st.dest = destStyleSheet
		p.styleID, p.styleName = -1, p.styleName[:0]
	case wPict:
		st.dest = destPict
		st.pict = &pictState{format: ImageUnknown, root: true}
	case wFootnote:
		st.dest = destFootnote
		st.footnote = p.newFootnote()
		p.startFootnoteRef(st.footnote.num)
	case wField:
		st.dest = destField
		st.field = &fieldState{}
	case wFldinst:
		if st.field != nil {
			st.dest = destFldInst
			st.field.instr = st.field.instr[:0]
		}
	case wFldrslt:
		if st.field != nil {
			st.dest = destFldRslt
			p.openFieldLink(st)
		}
	case wListtext, wPntext:
		st.dest = destListText
	case wListtable:
		st.dest = destListTable
	case wListoverridetable:
		st.dest = destListOverride
	case wShppict, wNonshppict:
		// Keep scanning so a nested \pict is handled.
	case wInfo, wGenerator, wHtmltag, wFromhtml, wObject, wObjdata, wThemedata,
		wColorschememapping, wLatentstyles, wDatastore, wXmlnstbl, wFiletbl,
		wRevtbl, wRsidtbl, wProtusertbl, wHeader, wFooter, wHeaderl, wFooterl,
		wHeaderf, wFooterf:
		st.ignore = true
		st.dest = destIgnore
	}
}
