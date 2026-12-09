// Package rtfwtf converts Rich Text Format (RTF) documents to HTML or Markdown.
//
// The converter is a single-pass scanner and state machine. The parser emits
// rendering events to a sink; it never builds an intermediate document model.
// A Converter is safe for concurrent use; each conversion uses its own pooled
// parser and sink.
package rtfwtf
