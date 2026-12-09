# rtfwtf

RTF to HTML and Markdown in pure Go.

The converter scans RTF in a single pass and streams rendering events into a
sink.

Requires Go 1.23 or newer.

## Usage

```go
import "github.com/rekk30/rtfwtf"

html, err := rtfwtf.FromBytes(rtf)
```

Markdown:

```go
c, err := rtfwtf.New(rtfwtf.WithFormat(rtfwtf.FormatMarkdown))
if err != nil {
    return err
}
md, err := c.FromBytes(rtf)
```

Several formats from one parse:

```go
c, err := rtfwtf.New(rtfwtf.WithFormats(rtfwtf.FormatHTML, rtfwtf.FormatMarkdown))
res, err := c.ConvertBytes(rtf)
html := res.Outputs[rtfwtf.FormatHTML]
md := res.Outputs[rtfwtf.FormatMarkdown]
```

The first requested format is the primary one and fills `Result.Output`. Single
format conversions leave `Result.Outputs` nil.

A converter is safe to use from multiple goroutines. For more than the output
string, use `Convert`, which returns a `Result` with the format, a render key
and a report:

```go
c := rtfwtf.NewDefault()

res, err := c.ConvertBytes(rtf)
fmt.Println(res.Output)
fmt.Println(res.Format, res.RenderKey, res.Report.OutputBytes)
```

## What it handles

- paragraphs, headings and alignment (HTML)
- bold, italic, underline, strikethrough, superscript and subscript
- fonts, font sizes, text colour and background colour (HTML)
- bulleted and numbered lists, including nesting
- tables, header rows and horizontal cell merges
- hyperlinks, including bookmark fragments
- footnotes
- PNG and JPEG images
- DIB images, wrapped as BMP
- Windows code pages and `\uN` Unicode escapes
- unknown control words and groups, which are skipped safely

HTML text and attributes are escaped. Hyperlinks only allow `http`, `https`,
`mailto`, `tel`, `url` and `swap`. `javascript:`, `vbscript:` and `data:` links
are rejected.

Markdown output drops what Markdown cannot represent: fonts, sizes, colours,
underline, alignment and cell widths. Merged cells are flattened into one cell
and reported as a diagnostic. Footnotes use the GFM `[^n]` extension.

## What it doesn't handle

- WMF and EMF images are dropped by default. Set `WithKeepUnsupportedImages(true)` for HTML data URIs, or use an
  image handler to convert them outside the library.
- No image rasterisation or storage. The library only produces bytes and URLs.
- Outlook encapsulated HTML (`\fromhtml`, `\htmltag`) is not rebuilt.
- Row spans and nested tables are not represented. Nested tables collapse into
  the outer cell, and Markdown reports merged cells as flattened.
- Fields other than HYPERLINK are ignored. Nested hyperlink fields keep only
  the outer link, and a link that spans a paragraph or cell boundary is closed
  at that boundary so the HTML stays valid.
- Malformed input is handled best-effort by default. Use `WithStrict(true)` to
  return an error.

## Images

Without a handler, HTML embeds images as data URIs and Markdown skips them. With
a handler, the handler decides the URL for both formats:

```go
c, err := rtfwtf.New(
    rtfwtf.WithFormat(rtfwtf.FormatMarkdown),
    rtfwtf.WithImageHandler(func(ctx context.Context, img rtfwtf.Image) (string, error) {
        // img.Data, img.Format, img.SourceSHA256, img.Index
        return store(ctx, img)
    }),
)
```

The handler receives WMF and EMF bytes even when HTML would drop them. Return
`rtfwtf.ErrSkipImage` to drop one image without failing the conversion. Any
other error fails the conversion and is wrapped by `rtfwtf.ErrImageHandler`.
Returning an empty URL without an error also fails.

## Options

| Option | What it does |
|---|---|
| `WithFormat(Format)` | `FormatHTML` (default) or `FormatMarkdown`; one output. |
| `WithFormats(...Format)` | Several outputs from one parse; first is primary. |
| `WithStrict(bool)` | Return `ErrMalformed` on unbalanced groups. |
| `WithKeepUnsupportedImages(bool)` | Keep WMF/EMF as HTML data URIs. Off by default. |
| `WithImageHandler(ImageHandler)` | Map images to asset URLs. |
| `WithLimits(Limits)` | Replace `DefaultLimits`. |
| `WithRenderKeyPart(string)` | Add a caller-defined part to `Result.RenderKey`. |

## Limits

`DefaultLimits` caps input at 256 MiB, one output at 256 MiB and one image at
64 MiB, with hard caps of 10,000 groups deep and 10,000,000 groups total.
`NoLimits` disables the byte limits; the hard caps still apply. Any limit
failure returns `ErrLimit`.

```go
c, err := rtfwtf.New(rtfwtf.WithLimits(rtfwtf.Limits{
    MaxInputBytes:  8 << 20,
    MaxOutputBytes: 16 << 20,
}))
```

## Performance

A sink per conversion keeps allocations proportional to the document.
Markdown is faster than HTML because it skips base64 encoding and font/colour
serialisation, and without an image handler it does not decode image payloads
at all. Run:

```bash
just bench
```

## Tests

```bash
go test ./...
go test -race ./...
```

Or run the full local check:

```bash
just check
```

Fuzz targets:

```bash
go test -run=^$ -fuzz=FuzzFromBytes -fuzztime=10s
go test -run=^$ -fuzz=FuzzMarkdown -fuzztime=10s
```

## License

MIT. See [LICENSE](LICENSE).
