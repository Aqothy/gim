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

// nodeAt finds the node position given offset
func (t *PieceTree) nodeAt(offset int) *NodePosition {
	node := t.root
	nodeStartOffset := 0
	for node != t.sentinel {
		// in left subtree
		if node.sizeLeft > offset {
			node = node.left
		} else if offset <= node.sizeLeft+node.piece.length {
			// in current node
			nodeStartOffset += node.sizeLeft
			ret := &NodePosition{
				node:            node,
				remainder:       offset - node.sizeLeft,
				nodeStartOffset: nodeStartOffset,
			}
			return ret
		} else { // in right subtree
			// offset is relative to the current node, so you go right you need to subtract left size and current piece size, also you already know its not in left subtree or current node
			offset -= node.sizeLeft + node.piece.length
			nodeStartOffset += node.sizeLeft + node.piece.length
			node = node.right
		}
	}

	return nil
}

// nodeAtPosition finds the node position given line number and column, 1 based line number and column
func (t *PieceTree) nodeAtPosition(lineNumber, column int) *NodePosition {
	node := t.root
	nodeStartOffset := 0

	// NOTE: lines = lfs + 1
	for node != t.sentinel {
		// in left subtree
		if node.left != t.sentinel && lineNumber-1 <= node.lfLeft {
			node = node.left
			// in the current node, but before the last line number
		} else if lineNumber-1 < node.lfLeft+node.piece.lineFeedCnt {
			// index of the line in node piece startlines
			index := lineNumber - (node.lfLeft + 1)
			prevOffset := t.getLineEndOffset(node, index-1)
			offset := t.getLineEndOffset(node, index)
			nodeStartOffset += node.sizeLeft
			ret := &NodePosition{
				node: node,
				// cap at offset to avoid column being greater than line length
				remainder:       min(prevOffset+column-1, offset),
				nodeStartOffset: nodeStartOffset,
			}
			return ret
			// line starts right after the last line break in the current node
		} else if node.lfLeft+node.piece.lineFeedCnt == lineNumber-1 {
			index := lineNumber - (node.lfLeft + 1)
			// offset up to the line that starts the last line in the piece
			prevOffset := t.getLineEndOffset(node, index-1)
			// if the column is within the line length, need this since the last line doesnt end with line break so the rest of the line is in the next node
			if prevOffset+column-1 <= node.piece.length {
				nodeStartOffset += node.sizeLeft
				ret := &NodePosition{
					node:            node,
					remainder:       prevOffset + column - 1,
					nodeStartOffset: nodeStartOffset,
				}
				return ret
			} else {
				// remove how much the last line in the current node contributes and hand off to the next node
				column -= node.piece.length - prevOffset
				break
			}
			// in right subtree
		} else {
			lineNumber -= node.lfLeft + node.piece.lineFeedCnt
			nodeStartOffset += node.sizeLeft + node.piece.length
			node = node.right
		}
	}

	// search in order to find node containing column from the hand off
	node = node.Next(t.sentinel)
	for node != t.sentinel {
		// the line youre looking for is in this node since there are line feeds meaning the continuation of last line ends in this node
		if node.piece.lineFeedCnt > 0 {
			// get the offset of the first piece line end
			offset := t.getLineEndOffset(node, 0)
			nodeStartOffset = t.getNodeOffset(node)
			ret := &NodePosition{
				node:            node,
				remainder:       min(column-1, offset),
				nodeStartOffset: nodeStartOffset,
			}
			return ret
		} else {
			// even if piece doesnt start a new line, column can still be in this piece if its less than the piece length
			if node.piece.length >= column-1 {
				nodeStartOffset = t.getNodeOffset(node)
				ret := &NodePosition{
					node:            node,
					remainder:       column - 1,
					nodeStartOffset: nodeStartOffset,
				}
				return ret
			} else { // continue onto next node, happens for very long lines
				column -= node.piece.length
			}
		}
		node = node.Next(t.sentinel)
	}

	return nil
}

// returns the byte offset from start piece to where Line N ends
func (t *PieceTree) getLineEndOffset(node *Node, index int) int {
	// guard against negative index
	if index < 0 {
		return 0
	}
	piece := node.piece
	lineStarts := t.buffers[piece.bufferIndex].lineStarts
	expectedLineStart := piece.start.line + index + 1
	// guard against out of bounds index
	if expectedLineStart > piece.end.line {
		return lineStarts[piece.end.line] + piece.end.column - (lineStarts[piece.start.line] + piece.start.column)
	}

	return lineStarts[expectedLineStart] - (lineStarts[piece.start.line] + piece.start.column)
}

func (t *PieceTree) getNodeOffset(node *Node) int {
	if node == nil || node == t.sentinel {
		return 0
	}
	pos := node.sizeLeft
	for node != t.root {
		if node.parent.right == node {
			pos += node.parent.sizeLeft + node.parent.piece.length
		}
		node = node.parent
	}
	return pos
}

// gets offset at given line number and column in the document
func (t *PieceTree) getOffsetAt(lineNumber, column int) int {
	node := t.root
	offset := 0

	for node != t.sentinel {
		if node.left != t.sentinel && lineNumber-1 <= node.lfLeft {
			node = node.left
		} else if lineNumber-1 < node.lfLeft+node.piece.lineFeedCnt {
			offset += node.sizeLeft
			prevOffset := t.getLineEndOffset(node, lineNumber-node.lfLeft-2)
			return offset + prevOffset + column - 1
		} else {
			lineNumber -= node.lfLeft + node.piece.lineFeedCnt
			offset += node.sizeLeft + node.piece.length
			node = node.right
		}
	}

	return offset
}

// gets line number and column at given offset
func (t *PieceTree) getPositionAt(offset int) Position {
	node := t.root
	lfCnt := 0
	originalOffset := offset

	for node != t.sentinel {
		if node.sizeLeft != 0 && offset <= node.sizeLeft {
			node = node.left
		} else if offset <= node.sizeLeft+node.piece.length {
			relativeLine, column := t.getIndexOf(node, offset-node.sizeLeft)
			// in the first line of the piece, could be in the middle of the line, need to look up previous lines to see where the line starts
			if relativeLine == 0 {
				lineStartOffset := t.getOffsetAt(lfCnt+1, 1)
				column = originalOffset - lineStartOffset
			}

			return Position{line: lfCnt + 1, column: column + 1}
		} else {
			offset -= node.sizeLeft + node.piece.length
			lfCnt += node.lfLeft + node.piece.lineFeedCnt
			// last node
			if node.right == t.sentinel {
				lineStartOffset := t.getOffsetAt(lfCnt+1, 1)
				// originalOffset - offset since originalOffset could be > than document length, this keeps column within bounds
				column := originalOffset - offset - lineStartOffset
				return Position{line: lfCnt + 1, column: column + 1}
			} else {
				node = node.right
			}
		}
	}

	return Position{line: 1, column: 1}
}

// index of line and column in a node given remainder offset, relative to the node start line
func (t *PieceTree) getIndexOf(node *Node, remainder int) (int, int) {
	pos := t.positionInBuffer(node, remainder)
	relativeLine := pos.line - node.piece.start.line

	return relativeLine, pos.column
}

// positionInBuffer converts the remainder offset in a node to a BufferCursor in the buffer
func (t *PieceTree) positionInBuffer(node *Node, remainder int) BufferCursor {
	piece := node.piece
	lineStarts := t.buffers[piece.bufferIndex].lineStarts
	startOffset := lineStarts[piece.start.line] + piece.start.column
	// offset youre looking for in the buffer
	targetOffset := startOffset + remainder
	low := piece.start.line
	high := piece.end.line

	mid := 0

	// binary search!
	for low <= high {
		// cur line
		mid = low + (high-low)/2

		// less than cur line
		if targetOffset < lineStarts[mid] {
			high = mid - 1
		} else if mid+1 < len(lineStarts) && targetOffset >= lineStarts[mid+1] { // greater than next line
			low = mid + 1
		} else { // if in between lineStarts[mid] and lineStarts[mid+1], then we found it
			break
		}
	}

	return BufferCursor{line: mid, column: targetOffset - lineStarts[mid]}
}

// byte offset of a cursor in a buffer
func (t *PieceTree) offsetInBuffer(bufferIndex int, cursor BufferCursor) int {
	lineStarts := t.buffers[bufferIndex].lineStarts
	return lineStarts[cursor.line] + cursor.column
}
