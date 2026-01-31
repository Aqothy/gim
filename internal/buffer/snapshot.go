package buffer

import (
	"bytes"
)

// Snapshot provides a point-in-time view of the document for async operations
// like saving, hashing, or cloning. It chunks large pieces into ~64KB chunks
// for memory-efficient streaming.
type Snapshot struct {
	pieces  []Piece
	tree    *PieceTree
	index   int
	eol     EOLType
	pending []byte // leftover from chunked reading
}

// CreateSnapshot creates a point-in-time snapshot of the document.
// The snapshot captures the current state even if the document is modified later.
func (t *PieceTree) CreateSnapshot(eol EOLType) *Snapshot {
	pieces := make([]Piece, 0, t.length/MaxBufferSize+1)
	for node := leftMost(t.root, t.sentinel); node != t.sentinel; node = node.Next(t.sentinel) {
		pieces = append(pieces, node.piece)
	}

	return &Snapshot{pieces: pieces, tree: t, index: 0, eol: eol}
}

// Read returns the next chunk of content (~64KB max) with EOL conversion applied.
// Returns (nil, false) when exhausted.
func (s *Snapshot) Read() ([]byte, bool) {
	// First, handle any pending chunked content from a large piece
	if len(s.pending) > 0 {
		content := s.pending
		if len(content) > MaxBufferSize {
			// Still have more than 64KB left, chunk it
			s.pending = content[MaxBufferSize:]
			return s.applyEOL(content[:MaxBufferSize]), true
		}
		// Last chunk of the large piece
		s.pending = nil
		return s.applyEOL(content), true
	}

	// Check if we've exhausted all pieces
	if s.index >= len(s.pieces) {
		return nil, false
	}

	piece := s.pieces[s.index]
	s.index++
	content := s.tree.getPieceContent(piece)

	// If piece is larger than MaxBufferSize, chunk it
	if len(content) > MaxBufferSize {
		s.pending = content[MaxBufferSize:]
		return s.applyEOL(content[:MaxBufferSize]), true
	}

	// Apply EOL conversion and return
	return s.applyEOL(content), true
}

// applyEOL converts LF to the desired EOL type
func (s *Snapshot) applyEOL(content []byte) []byte {
	if s.eol == LF || len(content) == 0 {
		return content
	}
	return s.applyEOLBytes(content)
}

// applyEOLBytes efficiently converts EOL characters using bytes.Replace
func (s *Snapshot) applyEOLBytes(content []byte) []byte {
	switch s.eol {
	case CR:
		return bytes.ReplaceAll(content, []byte{'\n'}, []byte{'\r'})
	case CRLF:
		return bytes.ReplaceAll(content, []byte{'\n'}, []byte{'\r', '\n'})
	default:
		return content
	}
}

// Reset resets the snapshot to the beginning for re-reading
func (s *Snapshot) Reset() {
	s.index = 0
	s.pending = nil
}
