package rtfwtf

import (
	"context"
	"fmt"
	"io"
	"reflect"
	"sync"
)

// maxRetainedBuffer keeps one huge document from pinning its buffers in the
// pool forever: anything above this is dropped after the conversion.
const maxRetainedBuffer = 8 << 20

// Result is one conversion.
type Result struct {
	// RenderKey identifies the parser and renderer configuration that produced
	// this output. It changes when the output would change. It records whether
	// an image handler is configured, not its identity; add handler versioning
	// with WithRenderKeyPart.
	RenderKey string
	// Output is the converted document.
	Output string
	// Format is the format of Output; for multi-format conversions it is the
	// first requested format.
	Format Format
	// Outputs holds every requested format when more than one was requested.
	// It is nil for single-format conversions.
	Outputs map[Format]string
	// Report describes the conversion.
	Report Report
}

// Converter is immutable and safe for concurrent use. Parsers and their buffers
// are pooled; the returned string is independent of the pool.
type Converter struct {
	opts options
	key  string
	pool sync.Pool
}

// New returns a converter with the given options.
func New(opts ...Option) (*Converter, error) {
	o := options{limits: DefaultLimits}
	for _, fn := range opts {
		if fn != nil {
			fn(&o)
		}
	}
	if len(o.formats) == 0 {
		if o.formatsSet {
			return nil, fmt.Errorf("rtfwtf: no output format")
		}
		o.formats = []Format{o.format}
	}
	seen := make(map[Format]bool, len(o.formats))
	formats := o.formats[:0]
	for _, f := range o.formats {
		if f != FormatHTML && f != FormatMarkdown {
			return nil, fmt.Errorf("rtfwtf: unknown format %d", f)
		}
		if seen[f] {
			continue
		}
		seen[f] = true
		formats = append(formats, f)
	}
	if len(formats) == 0 {
		return nil, fmt.Errorf("rtfwtf: no output format")
	}
	o.formats = formats
	o.format = formats[0]
	if o.limits.MaxInputBytes < 0 || o.limits.MaxOutputBytes < 0 || o.limits.MaxImageBytes < 0 ||
		o.limits.MaxDepth < 0 || o.limits.MaxGroups < 0 {
		return nil, fmt.Errorf("rtfwtf: limits must not be negative")
	}
	o.limits.MaxDepth = clamp(o.limits.MaxDepth, hardMaxDepth)
	o.limits.MaxGroups = clamp(o.limits.MaxGroups, hardMaxGroups)
	c := &Converter{opts: o, key: computeRenderKey(o)}
	c.pool.New = func() any { return newParser(o) }
	return c, nil
}

// NewDefault returns an HTML converter with the default limits.
func NewDefault() *Converter {
	c, err := New()
	if err != nil {
		panic(err)
	}
	return c
}

// FromReader converts RTF read from r using the default converter.
func FromReader(r io.Reader) (string, error) {
	return defaultConverter.FromReader(r)
}

// FromBytes converts RTF bytes using the default converter.
func FromBytes(b []byte) (string, error) {
	return defaultConverter.FromBytes(b)
}

var defaultConverter = NewDefault()

// Convert converts RTF bytes with ctx available to the image handler.
func (c *Converter) Convert(ctx context.Context, b []byte) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if lim := c.opts.limits.MaxInputBytes; lim > 0 && int64(len(b)) > lim {
		return Result{}, limitError("input bytes")
	}
	if len(b) == 0 {
		res := Result{Format: c.opts.format, RenderKey: c.key}
		if len(c.opts.formats) > 1 {
			res.Outputs = make(map[Format]string, len(c.opts.formats))
			for _, f := range c.opts.formats {
				res.Outputs[f] = ""
			}
		}
		return res, nil
	}
	p := c.pool.Get().(*parser)
	p.reset(ctx, b)
	res, err := p.run()
	if p.sink.Cap() <= maxRetainedBuffer {
		c.pool.Put(p)
	}
	if err != nil {
		return Result{}, err
	}
	res.RenderKey = c.key
	return res, nil
}

// ConvertBytes is Convert with a background context.
func (c *Converter) ConvertBytes(b []byte) (Result, error) {
	return c.Convert(context.Background(), b)
}

// FromReader converts RTF read from r.
func (c *Converter) FromReader(r io.Reader) (string, error) {
	if r == nil || (reflect.ValueOf(r).Kind() == reflect.Pointer && reflect.ValueOf(r).IsNil()) {
		return "", fmt.Errorf("nil reader")
	}
	lim := c.opts.limits.MaxInputBytes
	rd := r
	if lim > 0 {
		rd = io.LimitReader(r, lim+1)
	}
	b, err := io.ReadAll(rd)
	if err != nil {
		return "", fmt.Errorf("read rtf input: %w", err)
	}
	if lim > 0 && int64(len(b)) > lim {
		return "", limitError("input bytes")
	}
	return c.FromBytes(b)
}

// FromBytes converts RTF bytes to the configured format. The returned string
// is independent of the converter and safe to keep.
func (c *Converter) FromBytes(b []byte) (string, error) {
	res, err := c.ConvertBytes(b)
	if err != nil {
		return "", err
	}
	return res.Output, nil
}
