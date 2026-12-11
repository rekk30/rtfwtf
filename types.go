package rtfwtf

import (
	"context"
	"errors"
	"fmt"

	"github.com/rekk30/rtfwtf/internal/render"

	"golang.org/x/text/encoding/charmap"
)

// Format selects the output format of a conversion.
type Format uint8

const (
	// FormatHTML produces an HTML fragment.
	FormatHTML Format = iota
	// FormatMarkdown produces a Markdown document.
	FormatMarkdown
)

func (f Format) String() string {
	switch f {
	case FormatHTML:
		return "html"
	case FormatMarkdown:
		return "markdown"
	default:
		return "unknown"
	}
}

// ImageFormat identifies an embedded image payload.
type ImageFormat uint8

const (
	ImageUnknown ImageFormat = iota
	ImagePNG
	ImageJPEG
	ImageDIB
	ImageWMF
	ImageEMF
)

func (f ImageFormat) String() string {
	switch f {
	case ImagePNG:
		return "png"
	case ImageJPEG:
		return "jpeg"
	case ImageDIB:
		return "dib"
	case ImageWMF:
		return "wmf"
	case ImageEMF:
		return "emf"
	default:
		return "unknown"
	}
}

// Image is one embedded picture, passed to an ImageHandler.
//
// Data is owned by the converter and is only valid for the duration of the
// handler call. Copy it if the handler needs to keep it.
type Image struct {
	// Data is the canonical payload for this image: PNG/JPEG bytes unchanged,
	// BMP bytes for DIB, and raw WMF/EMF bytes.
	Data []byte
	// Format is the original RTF picture format. For DIB, Data is BMP-wrapped.
	Format ImageFormat
	// MIME matches Data, e.g. image/bmp for a DIB.
	MIME         string
	Alt          string
	WidthPx      int
	HeightPx     int
	Index        int // zero-based, in document order
	SourceSHA256 [32]byte
}

// ImageHandler maps an embedded image to a URL. The returned URL is used as-is
// by both the HTML and the Markdown renderer. Return ErrSkipImage to drop the
// image without failing the conversion. Returning an empty URL without an
// error fails the conversion; this catches a handler that forgot to build one.
type ImageHandler func(ctx context.Context, img Image) (src string, err error)

var (
	// ErrMalformed is returned in strict mode for unbalanced groups.
	ErrMalformed = errors.New("rtfwtf: malformed rtf")
	// ErrSkipImage asks the converter to drop an image.
	ErrSkipImage = errors.New("rtfwtf: skip image")
	// ErrImageHandler wraps a handler failure.
	ErrImageHandler = errors.New("rtfwtf: image handler")
	// ErrLimit is returned when a configured limit is exceeded.
	ErrLimit = errors.New("rtfwtf: limit exceeded")
)

type options struct {
	format                Format   // primary format
	formats               []Format // requested set, primary first
	formatsSet            bool
	strict                bool
	keepUnsupportedImages bool
	limits                Limits
	imageHandler          ImageHandler
	renderKeyParts        []string
}

// Option configures a Converter.
type Option func(*options)

// WithFormat selects one output format. The default is FormatHTML. The last
// call to WithFormat or WithFormats wins.
func WithFormat(f Format) Option {
	return func(o *options) {
		o.format = f
		o.formats = []Format{f}
		o.formatsSet = true
	}
}

// WithFormats requests several formats from one parse. The first format is the
// primary one. Duplicates are ignored; an empty set is rejected by New.
func WithFormats(formats ...Format) Option {
	return func(o *options) {
		o.formats = append(o.formats[:0], formats...)
		o.formatsSet = true
		if len(formats) > 0 {
			o.format = formats[0]
		}
	}
}

// WithStrict makes unbalanced input return ErrMalformed.
func WithStrict(v bool) Option { return func(o *options) { o.strict = v } }

// WithKeepUnsupportedImages keeps WMF and EMF payloads as HTML data URIs.
// Browsers render neither format. The image handler, when set, always receives
// WMF and EMF bytes regardless of this flag.
func WithKeepUnsupportedImages(v bool) Option {
	return func(o *options) { o.keepUnsupportedImages = v }
}

// WithLimits replaces the default limits. See NoLimits for the zero value.
func WithLimits(l Limits) Option { return func(o *options) { o.limits = l } }

// WithImageHandler sets the image URL handler. Without a handler, HTML output
// embeds images as data URIs and Markdown output skips them.
func WithImageHandler(h ImageHandler) Option { return func(o *options) { o.imageHandler = h } }

// WithRenderKeyPart adds a caller-defined component to Result.RenderKey.
func WithRenderKeyPart(part string) Option {
	return func(o *options) { o.renderKeyParts = append(o.renderKeyParts, part) }
}

type dest uint8

const (
	destNone dest = iota
	destIgnore
	destFontTbl
	destColorTbl
	destStyleSheet
	destPict
	destFootnote
	destField
	destFldInst
	destFldRslt
	destListTable
	destListOverride
	destListText
)

type style struct {
	bold, italic, under, strike bool
	sup, sub                    bool
	fg, bg                      int
	size                        int // half-points
	font                        int
}

type state struct {
	style
	ucSkip, skip int
	dest         dest
	starred      bool
	ignore       bool
	atGroupStart bool
	heading      int
	list         bool
	listLevel    int
	listOrdered  bool
	align        byte // 0, 'l', 'r', 'c', 'j'
	inTable      bool
	itap         int
	pict         *pictState
	footnote     *footnoteState
	field        *fieldState
}

type fieldState struct {
	instr     []byte
	linkOpen  bool
	linkDepth int
}

type footnoteState struct {
	text []byte
	num  int
}

type pictState struct {
	format ImageFormat
	data   []byte
	// width and height are the goal size in twips (\picwgoal, \pichgoal),
	// which is the display size Word uses.
	width, height int
	// srcWidth and srcHeight are \picw/\pich, in pixels for rasters and
	// device units for metafiles. They are only a fallback when no goal exists.
	srcWidth, srcHeight int
	skipData            bool
	root                bool
	nibble              byte
	haveNibble          bool
	overflow            bool
}

type rowState struct {
	header    bool
	widths    []int
	merges    []bool
	mergeNext bool
	cellIdx   int
	open      bool
	dirty     bool
	cellDirty bool
	paraBreak bool
}

type parser struct {
	sc    scanner
	opts  options
	ctx   context.Context
	st    *render.State
	sink  render.Sink
	multi *multiSink

	stack []state

	fonts        map[int]fontInfo
	colors       []string
	headings     map[int]int
	listOrder    map[int]bool
	listOverride map[int]int

	fontID    int
	fontName  []byte
	widthsBuf []int
	mergesBuf []bool

	colorR, colorG, colorB int

	styleID   int
	styleName []byte

	listID  int
	listNFC int

	tableOpen         bool
	tableClosePending bool
	tableWidthUnit    int
	tableWidthValue   int
	row               rowState

	paraOpen  bool
	styleOpen bool
	curStyle  style
	runStyle  render.RunStyle
	listStack []bool

	notes          []*footnoteState
	link           *fieldState
	decodePictures bool
	hasHTML        bool
	hasMarkdown    bool
	imageIndex     int
	groups         int
	maxDepth       int
	maxGroups      int
	maxImageBytes  int
	pendingSurr    rune
	runeBuf        [4]byte
	cp             *charmap.Charmap
	malformed      bool
}

type fontInfo struct {
	name string
}

func limitError(what string) error {
	return fmt.Errorf("%w: %s", ErrLimit, what)
}
