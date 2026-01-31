package buffer

import "bytes"

func isBasicASCIIBytes(content []byte) bool {
	for i := range content {
		b := content[i]
		if b == '\t' || b == '\n' || b == '\r' || (b >= 0x20 && b <= 0x7E) {
			continue
		}
		return false
	}
	return true
}

type PiecetreeBufferBuilder struct {
	chunks       []Buffer
	cr           int
	lf           int
	crlf         int
	pendingTail  byte
	bom          []byte
	isBasicASCII bool
}

func NewPiecetreeBufferBuilder() *PiecetreeBufferBuilder {
	return &PiecetreeBufferBuilder{isBasicASCII: true}
}

func (b *PiecetreeBufferBuilder) AcceptChunk(chunk []byte) {
	if len(chunk) == 0 {
		return
	}

	// Check ASCII on original chunk before any modifications
	if b.isBasicASCII && !isBasicASCIIBytes(chunk) {
		b.isBasicASCII = false
	}

	// Prepend any pending \r from previous chunk
	if b.pendingTail != 0 {
		combined := make([]byte, 1+len(chunk))
		combined[0] = b.pendingTail
		copy(combined[1:], chunk)
		chunk = combined
		b.pendingTail = 0
	}

	// Handle BOM on first chunk only, TODO: support other encodings?
	if len(b.chunks) == 0 && b.bom == nil && len(chunk) >= 3 {
		if chunk[0] == 0xEF && chunk[1] == 0xBB && chunk[2] == 0xBF {
			b.bom = []byte{0xEF, 0xBB, 0xBF}
			chunk = chunk[3:]
		}
	}

	// If chunk ends with \r, save it for next chunk to handle potential \r\n
	if len(chunk) > 0 {
		lastChar := chunk[len(chunk)-1]
		if lastChar == '\r' {
			b.pendingTail = lastChar
			chunk = chunk[:len(chunk)-1]
		}
	}

	// Skip empty chunk (happens if input was just BOM or just \r)
	if len(chunk) == 0 {
		return
	}

	starts, cr, lf, crlf := ComputeLineStarts(chunk)
	b.chunks = append(b.chunks, Buffer{
		content:    chunk,
		lineStarts: starts,
	})
	b.cr += cr
	b.lf += lf
	b.crlf += crlf
}

func (b *PiecetreeBufferBuilder) Finish() *PieceTree {
	// Flush any pending \r without the overhead of AcceptChunk
	if b.pendingTail != 0 {
		chunk := []byte{b.pendingTail}
		starts, cr, lf, crlf := ComputeLineStarts(chunk)
		b.chunks = append(b.chunks, Buffer{
			content:    chunk,
			lineStarts: starts,
		})
		b.cr += cr
		b.lf += lf
		b.crlf += crlf
		b.pendingTail = 0
	}

	outputEOL := detectEOL(b.cr, b.lf, b.crlf)
	chunks := b.chunks

	for i := range chunks {
		chunks[i].content = NormalizeTextEOL(chunks[i].content, []byte(LF))
		chunks[i].lineStarts, _, _, _ = ComputeLineStarts(chunks[i].content)
	}

	tree := NewPieceTree(chunks, outputEOL)
	tree.bom = b.bom
	tree.isBasicASCII = b.isBasicASCII
	return tree
}

func detectEOL(cr, lf, crlf int) EOLType {
	total := cr + lf + crlf
	if total == 0 {
		return LF
	}
	if cr+crlf > total/2 {
		return CRLF
	}
	return LF
}

// computeLineStartsLF computes line starts for LF-only content.
// Returns a slice starting with 0.
func computeLineStartsLF(content []byte) []int {
	starts, _, _, _ := computeLineStartsInternal(content, false)
	return starts
}

// ComputeLineStarts computes line starts and counts EOL types in the buffer.
// Returns line start offsets and counts of CR, LF, and CRLF sequences.
func ComputeLineStarts(buffer []byte) ([]int, int, int, int) {
	return computeLineStartsInternal(buffer, true)
}

// computeLineStartsInternal is the unified implementation for computing line starts.
// When trackEOLTypes is true, it counts CR, LF, and CRLF occurrences.
// When false, it only computes line starts
func computeLineStartsInternal(buffer []byte, trackEOLTypes bool) ([]int, int, int, int) {
	starts := []int{0}
	cr, lf, crlf := 0, 0, 0

	for i := 0; i < len(buffer); i++ {
		switch buffer[i] {
		case CR[0]:
			if i+1 < len(buffer) && buffer[i+1] == LF[0] {
				// \r\n case, only happens on windows
				if trackEOLTypes {
					crlf++
				}
				starts = append(starts, i+2)
				i++ // skip \n
			} else {
				// \r case old systems
				if trackEOLTypes {
					cr++
				}
				starts = append(starts, i+1)
			}
		case LF[0]:
			// \n case unix systems
			if trackEOLTypes {
				lf++
			}
			starts = append(starts, i+1)
		}
	}

	return starts, cr, lf, crlf
}

// NormalizeTextEOL replaces all \r\n, \r, \n with the given EOL sequence.
func NormalizeTextEOL(content []byte, eol []byte) []byte {
	// If normalizing to LF and there are no \r characters, the content is already normalized
	if len(eol) == 1 && bytes.IndexByte(content, '\r') == -1 {
		return content
	}

	result := make([]byte, 0, len(content))
	lastWritten := 0
	for i := 0; i < len(content); i++ {
		switch content[i] {
		case '\r':
			result = append(result, content[lastWritten:i]...)
			if i+1 < len(content) && content[i+1] == '\n' {
				i++ // Skip the \n of a \r\n
			}
			result = append(result, eol...)
			lastWritten = i + 1
		case '\n':
			result = append(result, content[lastWritten:i]...)
			result = append(result, eol...)
			lastWritten = i + 1
		}
	}
	result = append(result, content[lastWritten:]...)
	return result
}
