package buffer

func (t *PieceTree) NewNode(piece Piece) *Node {
	return &Node{piece: piece, color: red, left: t.sentinel, right: t.sentinel, parent: t.sentinel, sizeLeft: 0, lfLeft: 0}
}

// Insert new node to the right of given node in order
func (t *PieceTree) insertRight(node *Node, piece Piece) *Node {
	z := t.NewNode(piece)
	if t.root == t.sentinel {
		t.root = z
		z.color = black
	} else if node.right == t.sentinel {
		node.right = z
		z.parent = node
	} else {
		nextNode := leftMost(node.right, t.sentinel)
		nextNode.left = z
		z.parent = nextNode
	}

	t.insertFixup(z)
	return z
}

// Insert new node to the left of given node in order
func (t *PieceTree) insertLeft(node *Node, piece Piece) *Node {
	z := t.NewNode(piece)
	if t.root == t.sentinel {
		t.root = z
		z.color = black
	} else if node.left == t.sentinel {
		node.left = z
		z.parent = node
	} else {
		prev := rightMost(node.left, t.sentinel)
		prev.right = z
		z.parent = prev
	}
	t.insertFixup(z)
	return z
}

func NewPieceTree(chunks []Buffer, eol EOLType) *PieceTree {
	s := &Node{color: black, sizeLeft: 0, lfLeft: 0}
	// Self-link so sentinel children are always black and safe to dereference.
	s.left = s
	s.right = s
	s.parent = s
	buffers := []Buffer{{content: []byte{}, lineStarts: []int{0}}}
	lastNode := s

	pieceTree := &PieceTree{
		root:                s,
		sentinel:            s,
		lineCnt:             1,
		length:              0,
		lastChangeBufferPos: BufferCursor{line: 0, column: 0},
		outputEOL:           eol,
		buffers:             buffers,
	}

	for i := range chunks {
		chunk := &chunks[i]
		if len(chunk.content) > 0 {
			if chunk.lineStarts == nil {
				chunk.lineStarts, _, _, _ = ComputeLineStarts(chunk.content)
			}
			piece := Piece{
				bufferIndex: i + 1,
				start:       BufferCursor{line: 0, column: 0},
				end:         BufferCursor{line: len(chunk.lineStarts) - 1, column: len(chunk.content) - chunk.lineStarts[len(chunk.lineStarts)-1]},
				lineFeedCnt: len(chunk.lineStarts) - 1,
				length:      len(chunk.content),
			}
			pieceTree.buffers = append(pieceTree.buffers, *chunk)
			lastNode = pieceTree.insertRight(lastNode, piece)
		}
	}

	// TODO: implement search cache
	pieceTree.lastVisitedLine = lastVisitedLine{lineNum: 0, value: ""}
	pieceTree.computeBufferMetadata()

	return pieceTree
}

func (t *PieceTree) computeBufferMetadata() {
	x := t.root

	lfCnt := 1
	length := 0

	for x != t.sentinel {
		lfCnt += x.lfLeft + x.piece.lineFeedCnt
		length += x.sizeLeft + x.piece.length
		x = x.right
	}

	t.lineCnt = lfCnt
	t.length = length
}

type NodePosition struct {
	node *Node
	// offset you're looking for - nodeStartOffset
	remainder int
	// nodeStartOffset is the size of all the nodes before it traversed with in order
	nodeStartOffset int
}

func (t *PieceTree) createNewPieces(content []byte) []Piece {
	if len(content) > MaxBufferSize {
		// if content is too big, operations become too slow so split it into smaller cunks
		newPieces := []Piece{}
		for len(content) > MaxBufferSize {
			splitSize := MaxBufferSize
			split := content[:splitSize]
			content = content[splitSize:]
			lineStarts, _, _, _ := ComputeLineStarts(split)
			bufferIndex := len(t.buffers)
			t.buffers = append(t.buffers, Buffer{
				content:    split,
				lineStarts: lineStarts,
			})
			endLine := len(lineStarts) - 1
			piece := Piece{
				bufferIndex: bufferIndex,
				start:       BufferCursor{line: 0, column: 0},
				end:         BufferCursor{line: endLine, column: len(split) - lineStarts[endLine]},
				length:      len(split),
				lineFeedCnt: endLine,
			}
			newPieces = append(newPieces, piece)
		}
		if len(content) > 0 {
			lineStarts, _, _, _ := ComputeLineStarts(content)
			bufferIndex := len(t.buffers)
			t.buffers = append(t.buffers, Buffer{
				content:    content,
				lineStarts: lineStarts,
			})
			endLine := len(lineStarts) - 1
			piece := Piece{
				bufferIndex: bufferIndex,
				start:       BufferCursor{line: 0, column: 0},
				end:         BufferCursor{line: endLine, column: len(content) - lineStarts[endLine]},
				length:      len(content),
				lineFeedCnt: endLine,
			}
			newPieces = append(newPieces, piece)
		}
		return newPieces
	}

	// buffer 0 is the add buffer, always append text to the end of it
	oldBufSize := len(t.buffers[0].content)
	lineStarts, _, _, _ := ComputeLineStarts(content)

	if oldBufSize != 0 {
		for i := range lineStarts {
			lineStarts[i] += oldBufSize
		}
	}
	t.buffers[0].content = append(t.buffers[0].content, content...)
	t.buffers[0].lineStarts = append(t.buffers[0].lineStarts, lineStarts[1:]...)

	start := t.lastChangeBufferPos
	newBufSize := len(t.buffers[0].content)
	endIndex := len(t.buffers[0].lineStarts) - 1
	endColmn := newBufSize - t.buffers[0].lineStarts[endIndex]
	endPos := BufferCursor{line: endIndex, column: endColmn}

	piece := Piece{
		bufferIndex: 0,
		start:       start,
		end:         endPos,
		length:      newBufSize - oldBufSize,
		lineFeedCnt: endIndex - start.line,
	}
	t.lastChangeBufferPos = endPos

	return []Piece{piece}
}
