package rtfwtf

import "github.com/rekk30/rtfwtf/internal/render"

// DiagnosticKind classifies a non-fatal conversion note.
type DiagnosticKind uint8

const (
	// DiagnosticImageSkipped reports an image that was not emitted.
	DiagnosticImageSkipped DiagnosticKind = iota + 1
	// DiagnosticTableFlattened reports merged cells flattened into one cell.
	DiagnosticTableFlattened
	// DiagnosticTableNoHeader reports a table without a header row. Markdown
	// emits an empty header row.
	DiagnosticTableNoHeader
	// DiagnosticTableExtraHeader reports a header row after the first row.
	DiagnosticTableExtraHeader
	// DiagnosticTableRaggedRow reports a row with fewer cells than the widest.
	DiagnosticTableRaggedRow
)

// Diagnostic is one non-fatal note about a conversion.
type Diagnostic struct {
	Kind    DiagnosticKind
	Message string
}

// Report describes what one conversion produced.
type Report struct {
	// OutputBytes is the size of the returned output.
	OutputBytes int
	// Images is the number of embedded images found.
	Images int
	// ImagesSkipped is the number of images that no requested output could
	// show. With several formats, an image shown in at least one output is not
	// counted.
	ImagesSkipped int
	// Diagnostics lists non-fatal notes.
	Diagnostics []Diagnostic
}

// mapDiagnostics converts renderer diagnostics to the public type. Kind values
// are kept in the same order in both packages.
func mapDiagnostics(in []render.Diagnostic) []Diagnostic {
	if len(in) == 0 {
		return nil
	}
	out := make([]Diagnostic, len(in))
	for i, d := range in {
		out[i] = Diagnostic{Kind: DiagnosticKind(d.Kind), Message: d.Message}
	}
	return out
}
