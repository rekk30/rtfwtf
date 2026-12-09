package rtfwtf

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const multiRTF = `{\rtf1\ansi{\b Bold} and {\i italic}\par` +
	`\pard\ls1\ilvl0 item\par` +
	`\trowd\trhdr\cellx1000\intbl A\cell\row\pard\par` +
	`{\field{\*\fldinst HYPERLINK "https://example.com"}{\fldrslt link}}\par`

func TestMultiFormatMatchesSeparate(t *testing.T) {
	both, err := New(WithFormats(FormatHTML, FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	htmlConv, err := New(WithFormat(FormatHTML))
	if err != nil {
		t.Fatal(err)
	}
	mdConv, err := New(WithFormat(FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	res, err := both.ConvertBytes([]byte(multiRTF))
	if err != nil {
		t.Fatal(err)
	}
	wantHTML, err := htmlConv.FromBytes([]byte(multiRTF))
	if err != nil {
		t.Fatal(err)
	}
	wantMD, err := mdConv.FromBytes([]byte(multiRTF))
	if err != nil {
		t.Fatal(err)
	}
	if res.Outputs[FormatHTML] != wantHTML {
		t.Fatalf("html mismatch:\ngot  %q\nwant %q", res.Outputs[FormatHTML], wantHTML)
	}
	if res.Outputs[FormatMarkdown] != wantMD {
		t.Fatalf("markdown mismatch:\ngot  %q\nwant %q", res.Outputs[FormatMarkdown], wantMD)
	}
	if res.Output != wantHTML || res.Format != FormatHTML {
		t.Fatalf("primary wrong: format=%v", res.Format)
	}
	if res.Report.OutputBytes != len(wantHTML)+len(wantMD) {
		t.Fatalf("output bytes = %d, want %d", res.Report.OutputBytes, len(wantHTML)+len(wantMD))
	}
}

func TestMultiFormatPrimaryOrder(t *testing.T) {
	c, err := New(WithFormats(FormatMarkdown, FormatHTML))
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.ConvertBytes([]byte(`{\rtf1\ansi Hello\par}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != FormatMarkdown {
		t.Fatalf("primary = %v", res.Format)
	}
	if res.Output != "Hello\n" {
		t.Fatalf("primary output = %q", res.Output)
	}
	if res.Outputs[FormatHTML] != "<p>Hello</p>" {
		t.Fatalf("html = %q", res.Outputs[FormatHTML])
	}
}

func TestSingleFormatHasNoOutputsMap(t *testing.T) {
	res, err := NewDefault().ConvertBytes([]byte(`{\rtf1\ansi Hello\par}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Outputs != nil {
		t.Fatalf("unexpected Outputs: %v", res.Outputs)
	}
}

func TestMultiFormatDuplicateAndInvalid(t *testing.T) {
	c, err := New(WithFormats(FormatHTML, FormatHTML, FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.ConvertBytes([]byte(`{\rtf1\ansi x\par}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Outputs) != 2 {
		t.Fatalf("outputs = %v", res.Outputs)
	}
	if _, err := New(WithFormats()); err == nil {
		t.Fatal("empty format set accepted")
	}
	if _, err := New(WithFormats(FormatHTML, Format(9))); err == nil {
		t.Fatal("unknown format accepted")
	}
}

func TestMultiFormatRenderKey(t *testing.T) {
	one, err := New(WithFormat(FormatHTML))
	if err != nil {
		t.Fatal(err)
	}
	both, err := New(WithFormats(FormatHTML, FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	rev, err := New(WithFormats(FormatMarkdown, FormatHTML))
	if err != nil {
		t.Fatal(err)
	}
	if one.key == both.key || both.key == rev.key {
		t.Fatal("render key ignores format set or primary")
	}
}

func TestMultiFormatImagesNoHandler(t *testing.T) {
	c, err := New(WithFormats(FormatHTML, FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.ConvertBytes([]byte(`{\rtf1\ansi{\pict\pngblip\picwgoal15\pichgoal15 89504e470d0a1a0a}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Outputs[FormatHTML], "data:image/png") {
		t.Fatalf("html missing inline image: %q", res.Outputs[FormatHTML])
	}
	if strings.Contains(res.Outputs[FormatMarkdown], "![") {
		t.Fatalf("markdown should skip: %q", res.Outputs[FormatMarkdown])
	}
	if res.Report.Images != 1 || res.Report.ImagesSkipped != 0 {
		t.Fatalf("report = %+v", res.Report)
	}
}

func TestMultiFormatMetafileSkippedEverywhere(t *testing.T) {
	c, err := New(WithFormats(FormatHTML, FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.ConvertBytes([]byte(`{\rtf1\ansi{\pict\wmetafile8\picwgoal960\pichgoal480 010009000003}}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Outputs[FormatHTML], "<img") {
		t.Fatalf("wmf emitted in html: %q", res.Outputs[FormatHTML])
	}
	if res.Report.ImagesSkipped != 1 {
		t.Fatalf("report = %+v", res.Report)
	}
}

func TestMultiFormatImageHandlerShared(t *testing.T) {
	calls := 0
	c, err := New(
		WithFormats(FormatHTML, FormatMarkdown),
		WithImageHandler(func(context.Context, Image) (string, error) {
			calls++
			return "/assets/x", nil
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.ConvertBytes([]byte(`{\rtf1\ansi{\pict\pngblip\picwgoal15\pichgoal15 89504e470d0a1a0a}}`))
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("handler calls = %d", calls)
	}
	if !strings.Contains(res.Outputs[FormatHTML], `src="/assets/x"`) {
		t.Fatalf("html = %q", res.Outputs[FormatHTML])
	}
	if !strings.Contains(res.Outputs[FormatMarkdown], "](</assets/x>)") {
		t.Fatalf("markdown = %q", res.Outputs[FormatMarkdown])
	}
}

func TestMultiFormatOutputLimit(t *testing.T) {
	c, err := New(WithFormats(FormatHTML, FormatMarkdown), WithLimits(Limits{MaxOutputBytes: 5}))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.ConvertBytes([]byte(`{\rtf1\ansi Hello\par}`))
	if !errors.Is(err, ErrLimit) {
		t.Fatalf("err = %v", err)
	}
}

func TestMultiFormatEmptyInput(t *testing.T) {
	c, err := New(WithFormats(FormatHTML, FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.ConvertBytes(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Outputs) != 2 || res.Output != "" {
		t.Fatalf("res = %+v", res)
	}
}

func TestMultiFormatDiagnosticsNotDuplicated(t *testing.T) {
	c, err := New(WithFormats(FormatHTML, FormatMarkdown))
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.ConvertBytes([]byte(`{\rtf1\ansi\trowd\cellx1000\intbl A\cell\row\pard\par}`))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, d := range res.Report.Diagnostics {
		if d.Kind == DiagnosticTableNoHeader {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("diagnostics = %+v", res.Report.Diagnostics)
	}
}
