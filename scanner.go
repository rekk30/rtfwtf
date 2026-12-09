package rtfwtf

// scanner is a zero-allocation RTF lexer. Every token points into the input.
type tokenKind uint8

const (
	tokEOF tokenKind = iota
	tokText
	tokGroupStart
	tokGroupEnd
	tokControl
	tokHex
)

type token struct {
	kind   tokenKind
	text   []byte // text run, or control word bytes (without backslash)
	arg    int
	hasArg bool
	sym    byte
	hex    byte
	hexOK  bool
	bin    []byte
}

type scanner struct {
	src []byte
	i   int
}

func (s *scanner) next(t *token) {
	*t = token{}
	for s.i < len(s.src) {
		switch s.src[s.i] {
		case '{':
			s.i++
			t.kind = tokGroupStart
			return
		case '}':
			s.i++
			t.kind = tokGroupEnd
			return
		case '\r', '\n':
			s.i++
			continue
		case '\\':
			s.scanControl(t)
			return
		default:
			start := s.i
			for s.i < len(s.src) {
				switch s.src[s.i] {
				case '{', '}', '\\', '\r', '\n':
					goto done
				}
				s.i++
			}
		done:
			t.kind = tokText
			t.text = s.src[start:s.i]
			return
		}
	}
	t.kind = tokEOF
}

func (s *scanner) scanControl(t *token) {
	s.i++ // backslash
	if s.i >= len(s.src) {
		t.kind = tokEOF
		return
	}
	c := s.src[s.i]
	if c == '\'' {
		if s.i+2 >= len(s.src) {
			s.i = len(s.src)
			t.kind = tokEOF
			return
		}
		hi, ok1 := hexVal(s.src[s.i+1])
		lo, ok2 := hexVal(s.src[s.i+2])
		s.i += 3
		if !ok1 || !ok2 {
			t.kind = tokHex
			t.hex = 0
			return
		}
		t.kind = tokHex
		t.hex = hi<<4 | lo
		t.hexOK = true
		return
	}
	if !isLetter(c) {
		s.i++
		t.kind = tokControl
		t.sym = c
		return
	}
	start := s.i
	for s.i < len(s.src) && isLetter(s.src[s.i]) {
		s.i++
	}
	wordEnd := s.i
	sign := 1
	arg := 0
	hasArg := false
	if s.i < len(s.src) && s.src[s.i] == '-' {
		sign = -1
		s.i++
	}
	for s.i < len(s.src) && s.src[s.i] >= '0' && s.src[s.i] <= '9' {
		hasArg = true
		if arg < 1<<30 {
			arg = arg*10 + int(s.src[s.i]-'0')
			if arg > 1<<30 {
				arg = 1 << 30
			}
		}
		s.i++
	}
	if s.i < len(s.src) && s.src[s.i] == ' ' {
		s.i++
	}
	t.kind = tokControl
	t.text = s.src[start:wordEnd]
	if hasArg {
		t.arg = sign * arg
		t.hasArg = true
	}
	if len(t.text) == 3 && equalFoldBytes("bin", t.text) && t.hasArg && t.arg > 0 {
		n := t.arg
		if n > len(s.src)-s.i {
			n = len(s.src) - s.i
		}
		t.bin = s.src[s.i : s.i+n]
		s.i += n
	}
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func isLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
