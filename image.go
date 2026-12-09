package rtfwtf

import (
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/rekk30/rtfwtf/internal/render"
)

func (p *parser) appendHex(pic *pictState, b []byte) {
	if !p.decodePictures {
		pic.skipData = true
		return
	}
	for _, c := range b {
		v, ok := hexVal(c)
		if !ok {
			continue
		}
		if pic.haveNibble {
			p.runeBuf[0] = pic.nibble<<4 | v
			p.appendPictureBytes(pic, p.runeBuf[:1])
			pic.haveNibble = false
		} else {
			pic.nibble, pic.haveNibble = v, true
		}
	}
}

func (p *parser) appendHexByte(pic *pictState, b byte) {
	if !p.decodePictures {
		pic.skipData = true
		return
	}
	pic.haveNibble = false
	p.runeBuf[0] = b
	p.appendPictureBytes(pic, p.runeBuf[:1])
}

func (p *parser) appendPictureBytes(pic *pictState, b []byte) {
	if !p.decodePictures {
		pic.skipData = true
		return
	}
	if pic.overflow || len(b) == 0 {
		return
	}
	if p.maxImageBytes > 0 && len(pic.data)+len(b) > p.maxImageBytes {
		pic.overflow = true
		pic.data = pic.data[:0]
		return
	}
	pic.data = append(pic.data, b...)
}

func (p *parser) emitPict(st *state, pic *pictState) {
	if pic.skipData {
		p.imageIndex++
		p.st.IncImages()
		p.skipImage("no image handler")
		return
	}
	if pic.overflow {
		p.imageIndex++
		p.st.IncImages()
		p.skipImage("image exceeds the image size limit")
		return
	}
	if len(pic.data) == 0 {
		return
	}
	idx := p.imageIndex
	p.imageIndex++
	p.st.IncImages()

	format := pic.format
	if format == ImageUnknown {
		format = sniffFormat(pic.data)
	}
	alt := "embedded image"
	widthPx := pic.width / 15
	if widthPx <= 0 {
		widthPx = pic.srcWidth
	}
	heightPx := pic.height / 15
	if heightPx <= 0 {
		heightPx = pic.srcHeight
	}

	src := ""
	if p.opts.imageHandler != nil {
		handlerData := pic.data
		if format == ImageDIB {
			handlerData = dibToBMP(pic.data)
		}
		img := Image{
			Data:         handlerData,
			Format:       format,
			MIME:         mimeFor(format),
			Alt:          alt,
			WidthPx:      widthPx,
			HeightPx:     heightPx,
			Index:        idx,
			SourceSHA256: sha256.Sum256(pic.data),
		}
		s, err := p.opts.imageHandler(p.ctx, img)
		switch {
		case err != nil && errors.Is(err, ErrSkipImage):
			p.skipImage("image handler skipped the image")
			return
		case err != nil:
			p.st.Fail(fmt.Errorf("%w: %w", ErrImageHandler, err))
			return
		case s == "":
			p.st.Fail(fmt.Errorf("%w: handler returned an empty src", ErrImageHandler))
			return
		}
		src = s
	}

	if src == "" {
		// Without a handler only HTML can show an image, and only for formats
		// a browser renders. Markdown cannot use the raw bytes.
		if !p.hasHTML {
			p.skipImage("no image handler")
			return
		}
		if (format == ImageWMF || format == ImageEMF) && !p.opts.keepUnsupportedImages {
			p.skipImage("unsupported image format")
			return
		}
	}

	mime := mimeFor(format)
	var data []byte
	if src == "" {
		if format == ImageDIB {
			data = dibToBMP(pic.data)
		} else {
			data = pic.data
		}
	}

	p.ensurePara(st)
	p.ensureRow(st)
	p.markRowDirty()
	p.sink.Image(render.ImageEvent{
		Src:      src,
		Data:     data,
		MIME:     mime,
		Alt:      alt,
		WidthPx:  widthPx,
		HeightPx: heightPx,
	})
}

func (p *parser) skipImage(msg string) {
	p.st.IncImagesSkipped()
	p.st.AddDiagnostic(render.KindImageSkipped, msg)
}

func mimeFor(f ImageFormat) string {
	switch f {
	case ImagePNG:
		return "image/png"
	case ImageJPEG:
		return "image/jpeg"
	case ImageDIB:
		return "image/bmp"
	case ImageWMF:
		return "image/wmf"
	case ImageEMF:
		return "image/emf"
	default:
		return "application/octet-stream"
	}
}

func sniffFormat(b []byte) ImageFormat {
	if len(b) >= 8 && b[0] == 0x89 && b[1] == 'P' && b[2] == 'N' && b[3] == 'G' {
		return ImagePNG
	}
	if len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF {
		return ImageJPEG
	}
	if isEMF(b) {
		return ImageEMF
	}
	if isWMF(b) {
		return ImageWMF
	}
	if len(b) >= 4 {
		// A DIB starts with its BITMAPINFOHEADER size, not a magic string.
		switch le32(b[0:4]) {
		case 12, 40, 52, 56, 108, 124:
			return ImageDIB
		}
	}
	return ImageUnknown
}

// isEMF checks the EMF header: type 1, declared size at least 88 bytes, and
// the " EMF" signature at offset 40.
func isEMF(b []byte) bool {
	if len(b) < 44 || b[0] != 1 || b[1] != 0 || b[2] != 0 || b[3] != 0 {
		return false
	}
	if le32(b[4:8]) < 88 {
		return false
	}
	return b[40] == ' ' && b[41] == 'E' && b[42] == 'M' && b[43] == 'F'
}

// isWMF checks placeable WMF magic or a standard WMF header (type 1, header
// size 9 words).
func isWMF(b []byte) bool {
	if len(b) >= 4 && b[0] == 0xD7 && b[1] == 0xCD && b[2] == 0xC6 && b[3] == 0x9A {
		return true
	}
	return len(b) >= 4 && b[0] == 1 && b[1] == 0 && b[2] == 9 && b[3] == 0
}

func dibToBMP(dib []byte) []byte {
	if len(dib) < 40 {
		return dib
	}
	infoSize := int(le32(dib[0:4]))
	if infoSize < 40 || infoSize > len(dib) {
		return dib
	}
	pixelOffset := 14 + infoSize
	if len(dib) >= 36 {
		bitCount := int(le16(dib[14:16]))
		colorsUsed := int(le32(dib[32:36]))
		colors := colorsUsed
		if colors == 0 && bitCount > 0 && bitCount <= 8 {
			colors = 1 << bitCount
		}
		if colors < 0 {
			colors = 0
		}
		palette := colors * 4
		if infoSize == 40 {
			switch le32(dib[16:20]) {
			case 3:
				palette += 12
			case 6:
				palette += 16
			}
		}
		if palette > 0 && infoSize+palette <= len(dib) {
			pixelOffset += palette
		}
	}
	if pixelOffset > 14+len(dib) {
		pixelOffset = 14 + len(dib)
	}
	fileSize := 14 + len(dib)
	out := make([]byte, 14, 14+len(dib))
	out[0], out[1] = 'B', 'M'
	put32(out[2:6], uint32(fileSize))      //nolint:gosec // DIB input is bounded by memory
	put32(out[10:14], uint32(pixelOffset)) //nolint:gosec // checked above
	out = append(out, dib...)
	return out
}

func le16(b []byte) uint16 { return uint16(b[0]) | uint16(b[1])<<8 }
func le32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

func put32(b []byte, v uint32) {
	b[0], b[1], b[2], b[3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24) //nolint:gosec // splitting uint32 into bytes
}
