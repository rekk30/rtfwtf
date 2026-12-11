package rtfwtf

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
)

func must(t *testing.T, in string) string {
	t.Helper()
	got, err := FromBytes([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestBasicFormatting(t *testing.T) {
	got := must(t, `{\rtf1\ansi{\b Bold} and {\i italic} and {\ul under}\par}`)
	want := `<p><strong>Bold</strong> and <em>italic</em> and <u>under</u></p>`
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestWhitespaceBetweenFormattedRuns(t *testing.T) {
	got := must(t, `{\rtf1\ansi Plain {\b bold} {\i italic}\par}`)
	if !strings.Contains(got, `Plain <strong>bold</strong> <em>italic</em>`) {
		t.Fatalf("spaces lost: %q", got)
	}
}

func TestStarredDestinationIgnored(t *testing.T) {
	got := must(t, `{\rtf1\ansi{\*\generator rtfbench;}Hello\par}`)
	if strings.Contains(got, "rtfbench") {
		t.Fatalf("metadata leaked: %q", got)
	}
	if !strings.Contains(got, "Hello") {
		t.Fatalf("text missing: %q", got)
	}
}

func TestCodePageZeroFallsBackTo1252(t *testing.T) {
	got := must(t, "{\\rtf1\\ansi\\ansicpg0 \\'93hi\\'94}")
	if !strings.Contains(got, "\u201chi\u201d") {
		t.Fatalf("got %q", got)
	}
}

func TestSurrogatePair(t *testing.T) {
	got := must(t, `{\rtf1\ansi \u-10179?\u-8704?}`)
	if !strings.Contains(got, "\U0001F600") {
		t.Fatalf("got %q", got)
	}
}

func TestHyperlink(t *testing.T) {
	got := must(t, `{\rtf1\ansi{\field{\*\fldinst HYPERLINK "https://example.com"}{\fldrslt click}}}`)
	if !strings.Contains(got, `<a href="https://example.com">`) || !strings.Contains(got, "click") {
		t.Fatalf("got %q", got)
	}
}

func TestJavascriptHyperlinkDropped(t *testing.T) {
	got := must(t, `{\rtf1\ansi{\field{\*\fldinst HYPERLINK "javascript:alert(1)"}{\fldrslt click}}}`)
	if strings.Contains(strings.ToLower(got), "javascript:") || strings.Contains(got, "<a ") {
		t.Fatalf("unsafe link: %q", got)
	}
	if !strings.Contains(got, "click") {
		t.Fatalf("text missing: %q", got)
	}
}

func TestTable(t *testing.T) {
	got := must(t, `{\rtf1\ansi\trowd\cellx1000\cellx2000\intbl A\cell B\cell\row\pard\par}`)
	if !strings.Contains(got, "<table>") || !strings.Contains(got, "<td") || !strings.Contains(got, "A") || !strings.Contains(got, "B") {
		t.Fatalf("got %q", got)
	}
	if strings.Count(got, "<table>") != 1 {
		t.Fatalf("table split: %q", got)
	}
}

func TestTableWidth(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "percent value before unit",
			in:   `{\rtf1\ansi\trowd\trwWidth4900\trftsWidth2\cellx480\cellx975\intbl A\cell B\cell\row\pard\par}`,
			want: `<table width="98%">`,
		},
		{
			name: "percent unit before value",
			in:   `{\rtf1\ansi\trowd\trftsWidth2\trwWidth4900\cellx480\cellx975\intbl A\cell B\cell\row\pard\par}`,
			want: `<table width="98%">`,
		},
		{
			name: "twips",
			in:   `{\rtf1\ansi\trowd\trftsWidth1\trwWidth3000\cellx1000\cellx2000\intbl A\cell B\cell\row\pard\par}`,
			want: `<table width="200">`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := must(t, tc.in)
			if !strings.Contains(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestList(t *testing.T) {
	got := must(t, `{\rtf1\ansi\pard\ls1\ilvl0 first\par\pard\ls1\ilvl0 second\par}`)
	if !strings.Contains(got, "<ul>") || strings.Count(got, "<li>") != 2 {
		t.Fatalf("got %q", got)
	}
}

func TestImage(t *testing.T) {
	// 1x1 PNG as RTF hex.
	got := must(t, `{\rtf1\ansi{\pict\pngblip\picw1\pich1\picwgoal15\pichgoal15 89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c4890000000d4944415478da63f8cf00000003000100c6c7b5b90000000049454e44ae426082}}`)
	if !strings.Contains(got, "data:image/png;base64,") {
		t.Fatalf("got %q", got)
	}
}

func TestXSSEscaped(t *testing.T) {
	got := must(t, `{\rtf1\ansi <script>alert(1)</script>}`)
	if strings.Contains(got, "<script>") {
		t.Fatalf("unescaped: %q", got)
	}
	if !strings.Contains(got, "&lt;script&gt;") {
		t.Fatalf("got %q", got)
	}
}

func TestMalformedBestEffortAndStrict(t *testing.T) {
	got, err := FromBytes([]byte(`{\rtf1\ansi Hello`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "Hello") {
		t.Fatalf("got %q", got)
	}
	strict, err := New(WithStrict(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := strict.FromBytes([]byte(`{\rtf1\ansi Hello`)); err == nil {
		t.Fatal("strict accepted unbalanced input")
	}
}

func TestConvertStopsOnContextCancellation(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{\rtf1\ansi `)
	for i := 0; i < 2048; i++ {
		sb.WriteString(`a\par `)
	}
	sb.WriteString(`}`)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewDefault().Convert(ctx, []byte(sb.String())); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestConcurrent(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	in := []byte(`{\rtf1\ansi{\b Bold} and {\i italic}\par}`)
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.FromBytes(in); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}
