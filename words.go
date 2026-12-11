package rtfwtf

// Control-word IDs. The scanner returns a byte slice into the input; lookup
// hashes those bytes without allocating a string.
const (
	wUnknown uint16 = iota
	wAnsicpg
	wUc
	wU
	wPar
	wLine
	wTab
	wB
	wI
	wUl
	wUlnone
	wStrike
	wStriked
	wSuper
	wSub
	wNosupersub
	wCf
	wHighlight
	wCb
	wFs
	wQl
	wQr
	wQc
	wQj
	wPlain
	wOutlinelevel
	wS
	wLs
	wIlvl
	wLevelnfc
	wPnlvlbody
	wPnlvlblt
	wTrowd
	wTrhdr
	wTrftsWidth
	wTrwWidth
	wIntbl
	wClmrg
	wCellx
	wCell
	wNestcell
	wRow
	wNestrow
	wPngblip
	wJpegblip
	wDibitmap
	wWmetafile
	wEmfblip
	wPicwgoal
	wPichgoal
	wPicw
	wPich
	wBullet
	wEmdash
	wEndash
	wLquote
	wRquote
	wLdblquote
	wRdblquote
	wEnspace
	wEmspace
	wQmspace
	wSect
	wPage
	wPard
	wField
	wFldinst
	wFldrslt
	wFonttbl
	wColortbl
	wStylesheet
	wInfo
	wPict
	wFootnote
	wListtext
	wPntext
	wListtable
	wListoverridetable
	wListid
	wLevelstartat
	wHeader
	wFooter
	wHeaderl
	wFooterl
	wHeaderf
	wFooterf
	wFromhtml
	wHtmltag
	wGenerator
	wF
	wRed
	wGreen
	wBlue
	wShppict
	wNonshppict
	wItap
	wObject
	wObjdata
	wThemedata
	wColorschememapping
	wLatentstyles
	wDatastore
	wXmlnstbl
	wFiletbl
	wRevtbl
	wRsidtbl
	wProtusertbl
)

type wordSlot struct {
	key string
	id  uint16
}

const wordTableSize = 1024

var wordTable [wordTableSize]wordSlot

func init() {
	// Explicit IDs for entries whose position in the slice above is not the
	// constant order (the slice is documentation-friendly, not authoritative).
	for k, id := range map[string]uint16{
		"ansicpg": wAnsicpg, "uc": wUc, "u": wU, "par": wPar, "line": wLine,
		"tab": wTab, "b": wB, "i": wI, "ul": wUl, "ulnone": wUlnone,
		"strike": wStrike, "striked": wStriked, "super": wSuper, "sub": wSub,
		"nosupersub": wNosupersub, "cf": wCf, "highlight": wHighlight, "cb": wCb,
		"fs": wFs, "ql": wQl, "qr": wQr, "qc": wQc, "qj": wQj, "plain": wPlain,
		"outlinelevel": wOutlinelevel, "s": wS, "ls": wLs, "ilvl": wIlvl,
		"levelnfc": wLevelnfc, "pnlvlbody": wPnlvlbody, "pnlvlblt": wPnlvlblt,
		"trowd": wTrowd, "trhdr": wTrhdr,
		"trftsWidth": wTrftsWidth, "trwWidth": wTrwWidth, "intbl": wIntbl,
		"clmrg": wClmrg, "cellx": wCellx, "cell": wCell, "nestcell": wNestcell,
		"row": wRow, "nestrow": wNestrow, "pngblip": wPngblip,
		"jpegblip": wJpegblip, "dibitmap": wDibitmap, "wmetafile": wWmetafile,
		"emfblip": wEmfblip, "picwgoal": wPicwgoal, "pichgoal": wPichgoal,
		"picw": wPicw, "pich": wPich, "bullet": wBullet, "emdash": wEmdash,
		"endash": wEndash, "lquote": wLquote, "rquote": wRquote,
		"ldblquote": wLdblquote, "rdblquote": wRdblquote, "enspace": wEnspace,
		"emspace": wEmspace, "qmspace": wQmspace, "sect": wSect, "page": wPage,
		"pard": wPard, "field": wField, "fldinst": wFldinst,
		"fldrslt": wFldrslt, "fonttbl": wFonttbl, "colortbl": wColortbl,
		"stylesheet": wStylesheet, "info": wInfo, "pict": wPict,
		"footnote": wFootnote, "listtext": wListtext, "pntext": wPntext,
		"listtable": wListtable, "listoverridetable": wListoverridetable,
		"listid": wListid, "levelstartat": wLevelstartat,
		"header": wHeader, "footer": wFooter, "headerl": wHeaderl,
		"footerl": wFooterl, "headerf": wHeaderf, "footerf": wFooterf,
		"fromhtml": wFromhtml, "htmltag": wHtmltag, "generator": wGenerator,
		"f": wF, "red": wRed, "green": wGreen,
		"blue": wBlue, "shppict": wShppict,
		"nonshppict": wNonshppict, "itap": wItap,
		"object": wObject, "objdata": wObjdata,
		"themedata": wThemedata, "colorschememapping": wColorschememapping,
		"latentstyles": wLatentstyles, "datastore": wDatastore,
		"xmlnstbl": wXmlnstbl, "filetbl": wFiletbl, "revtbl": wRevtbl,
		"rsidtbl": wRsidtbl, "protusertbl": wProtusertbl,
	} {
		insertWord(k, id)
	}
}

func insertWord(k string, id uint16) {
	h := hashWord(k) & (wordTableSize - 1)
	for i := 0; i < wordTableSize; i++ {
		idx := (h + uint32(i)) & (wordTableSize - 1)
		if wordTable[idx].key == "" {
			wordTable[idx] = wordSlot{key: k, id: id}
			return
		}
		if wordTable[idx].key == k {
			return
		}
	}
}

func hashWord(s string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		h ^= uint32(c)
		h *= 16777619
	}
	return h
}

func hashBytes(b []byte) uint32 {
	var h uint32 = 2166136261
	for _, c := range b {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		h ^= uint32(c)
		h *= 16777619
	}
	return h
}

func lookupWord(b []byte) uint16 {
	h := hashBytes(b) & (wordTableSize - 1)
	for i := 0; i < 32; i++ {
		idx := (h + uint32(i)) & (wordTableSize - 1)
		k := wordTable[idx].key
		if k == "" {
			return wUnknown
		}
		if len(k) == len(b) && equalFoldBytes(k, b) {
			return wordTable[idx].id
		}
	}
	return wUnknown
}

func equalFoldBytes(a string, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
