package buffer

import "bytes"

type PiecetreeBufferBuilder struct {
	chunks      []Buffer
	cr          int
	lf          int
	crlf        int
	pendingTail byte
}

func NewPiectreeBufferBuilder() *PiecetreeBufferBuilder {
	return &PiecetreeBufferBuilder{}
}

func (b *PiecetreeBufferBuilder) AcceptChunk(chunk []byte) {
	if len(chunk) == 0 {
		return
	}

	if b.pendingTail != 0 {
		chunk = append([]byte{b.pendingTail}, chunk...)
		b.pendingTail = 0
	}

	if len(chunk) == 0 {
		return
	}

	// If it ends with \r, keep it for the next chunk so we don't split \r\n.
	lastChar := chunk[len(chunk)-1]
	if lastChar == '\r' {
		b.pendingTail = lastChar
		chunk = chunk[:len(chunk)-1]
	}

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
	if b.pendingTail != 0 {
		b.AcceptChunk([]byte{b.pendingTail})
		b.pendingTail = 0
	}

	outputEOL := detectEOL(b.cr, b.lf, b.crlf)
	chunks := b.chunks

	for i := range chunks {
		// normalize in memory buffer
		chunks[i].content = NormalizeTextEOL(chunks[i].content, []byte(LF))
		chunks[i].lineStarts, _, _, _ = ComputeLineStarts(chunks[i].content)
	}

	tree := NewPieceTree(chunks, outputEOL)
	return tree
}

func detectEOL(cr, lf, crlf int) EOLType {
	total := cr + lf + crlf
	// no lines found, default to LF
	if total == 0 {
		return LF
	}
	if cr+crlf > total/2 {
		return CRLF
	}
	return LF
}

func ComputeLineStarts(buffer []byte) ([]int, int, int, int) {
	starts := []int{0}
	cr, lf, crlf := 0, 0, 0

	for i := 0; i < len(buffer); i++ {
		switch buffer[i] {
		case CR[0]:
			if i+1 < len(buffer) && buffer[i+1] == LF[0] {
				// \r\n case, only happens on windows
				crlf++
				starts = append(starts, i+2)
				i++ // skip \n
			} else {
				// \r case old systems
				cr++
				starts = append(starts, i+1)
			}
		case LF[0]:
			// \n case unix systems
			lf++
			starts = append(starts, i+1)
		}
	}

	return starts, cr, lf, crlf
}

// replace all \r\n, \r, \n with the given eol
func NormalizeTextEOL(content []byte, eol []byte) []byte {
	// fast path for unix, sorry windows :(
	if len(eol) == 1 && !bytes.Contains(content, []byte("\r")) {
		return content
	}

	result := make([]byte, 0, len(content))
	for i := 0; i < len(content); i++ {
		switch {
		case content[i] == '\r':
			if i+1 < len(content) && content[i+1] == '\n' {
				i++ // Skip the \n of a \r\n
			}
			result = append(result, eol...)
		case content[i] == '\n':
			result = append(result, eol...)
		default:
			result = append(result, content[i])
		}
	}
	return result
}
