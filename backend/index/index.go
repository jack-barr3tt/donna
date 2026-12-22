// Package index is the shared document index integrations write into (spec §8.4.2).
// Ticket 030 fills in chunking, search and storage.
package index

import "context"

// Trust is the trust level of indexed content.
type Trust string

const (
	TrustTrusted   Trust = "trusted"
	TrustUntrusted Trust = "untrusted"
)

// Document is one item an integration supplies to the index.
type Document struct {
	ID       string
	Title    string
	Content  string
	Metadata map[string]any
	Trust    Trust
}

// Writer accepts documents for the shared index.
type Writer interface {
	Put(ctx context.Context, doc Document) error
}

// MemoryWriter stores documents in memory for tests.
type MemoryWriter struct {
	Docs []Document
}

// Put implements Writer.
func (w *MemoryWriter) Put(_ context.Context, doc Document) error {
	w.Docs = append(w.Docs, doc)
	return nil
}
