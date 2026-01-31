package buffer

import (
	"bufio"
	"os"
)

func (t *PieceTree) newNode(piece Piece) *Node {
	return &Node{piece: piece, color: red, left: t.sentinel, right: t.sentinel, parent: t.sentinel, sizeLeft: 0, lfLeft: 0}
}

func (t *PieceTree) updateTreeMetadata(x *Node, delta int, lineFeedCntDelta int) {
	// update tree length and lineCnt
	t.length += delta
	t.lineCnt += lineFeedCntDelta

	// update sizeLeft and lfLeft for all ancestor nodes
	for x != t.root && x != t.sentinel {
		if x.parent.left == x {
			x.parent.sizeLeft += delta
			x.parent.lfLeft += lineFeedCntDelta
		}
		x = x.parent
	}
}

func (t *PieceTree) Insert(offset int, content []byte) {
	t.lastVisitedLine = lastVisitedLine{}
	if len(content) == 0 {
		return
	}

	content = NormalizeTextEOL(content, []byte(LF))

	if t.isBasicASCII && !isBasicASCIIBytes(content) {
		t.isBasicASCII = false
	}

	t.invalidateSearchCache(offset)

	if t.root != t.sentinel {
		pos := t.nodeAt(offset)
		if pos == nil {
			return
		}
		node := pos.node
		piece := node.piece
		nodeStartOffset := pos.nodeStartOffset
		bufferIndex := piece.bufferIndex
		cursorPosInBuffer := t.positionInBuffer(node, pos.remainder)

		// PERF: if inserting in add buffer, and last changed piece ended here, and at the end of the piece, and the content is small enough, just append to that piece instead creating new pieces/nodes
		if node.piece.bufferIndex == 0 && piece.end.line == t.lastChangeBufferPos.line && piece.end.column == t.lastChangeBufferPos.column && (nodeStartOffset+piece.length == offset) && len(content) < MaxBufferSize {
			// append to last change buffer if inserting at the end of it and its the add buffer
			t.appendToNode(node, content)
			return
		}

		// inserting at the start of a node
		if nodeStartOffset == offset {
			t.insertContentToNodeLeft(content, node)
		} else if nodeStartOffset+node.piece.length > offset {
			// inserting into middle of a node, need to break current node into left and right pieces

			// right piece after insertion point
			newRightPiece := Piece{
				bufferIndex: bufferIndex,
				start:       cursorPosInBuffer,
				end:         piece.end,
				lineFeedCnt: piece.end.line - cursorPosInBuffer.line,
				length:      t.offsetInBuffer(bufferIndex, piece.end) - t.offsetInBuffer(bufferIndex, cursorPosInBuffer),
			}

			// shrink current node to be left piece before insertion point
			t.moveNodeTail(node, cursorPosInBuffer)

			newPieces := t.createNewPieces(content)
			if newRightPiece.length > 0 {
				t.insertRight(node, newRightPiece)
			}

			// insert new pieces in between
			tmpNode := node
			for i := range newPieces {
				piece := newPieces[i]
				tmpNode = t.insertRight(tmpNode, piece)
			}
		} else {
			t.insertContentToNodeRight(content, node)
		}
	} else {
		// empty tree, just insert new pieces
		pieces := t.createNewPieces(content)
		node := t.insertLeft(nil, pieces[0])

		for i := 1; i < len(pieces); i++ {
			piece := pieces[i]
			node = t.insertRight(node, piece)
		}
	}
}

func (t *PieceTree) moveNodeHead(node *Node, pos BufferCursor) {
	piece := node.piece
	originalLfCnt := piece.lineFeedCnt
	originalStartOffset := t.offsetInBuffer(piece.bufferIndex, piece.start)

	newStart := pos
	newLineFeedCnt := piece.end.line - newStart.line
	newStartOffset := t.offsetInBuffer(piece.bufferIndex, newStart)
	sizeDelta := originalStartOffset - newStartOffset
	lfDelta := newLineFeedCnt - originalLfCnt
	newLength := piece.length + sizeDelta
	node.piece = Piece{
		bufferIndex: piece.bufferIndex,
		start:       newStart,
		end:         piece.end,
		lineFeedCnt: newLineFeedCnt,
		length:      newLength,
	}

	t.updateTreeMetadata(node, sizeDelta, lfDelta)
}

// splits node into two nodes
func (t *PieceTree) splitNode(node *Node, start, end BufferCursor) {
	piece := node.piece
	originalStartPos := piece.start
	originalEndPos := piece.end

	oldLength := piece.length
	oldLFCnt := piece.lineFeedCnt
	newEnd := start
	newLineFeedCnt := newEnd.line - piece.start.line
	newLength := t.offsetInBuffer(piece.bufferIndex, start) - t.offsetInBuffer(piece.bufferIndex, originalStartPos)

	// left node
	node.piece = Piece{
		bufferIndex: piece.bufferIndex,
		start:       piece.start,
		end:         newEnd,
		lineFeedCnt: newLineFeedCnt,
		length:      newLength,
	}

	t.updateTreeMetadata(node, newLength-oldLength, newLineFeedCnt-oldLFCnt)

	// right node
	newPiece := Piece{
		bufferIndex: piece.bufferIndex,
		start:       end,
		end:         originalEndPos,
		lineFeedCnt: originalEndPos.line - end.line,
		length:      t.offsetInBuffer(piece.bufferIndex, originalEndPos) - t.offsetInBuffer(piece.bufferIndex, end),
	}

	t.insertRight(node, newPiece)
}

// moves buffercursor of the end of the node to pos
func (t *PieceTree) moveNodeTail(node *Node, pos BufferCursor) {
	piece := node.piece
	originalLfCnt := piece.lineFeedCnt
	originalEndOffset := t.offsetInBuffer(piece.bufferIndex, piece.end)
	newEnd := pos
	newEndOffset := t.offsetInBuffer(piece.bufferIndex, newEnd)
	newLineFeedCnt := newEnd.line - piece.start.line

	lfDelta := newLineFeedCnt - originalLfCnt
	sizeDelta := newEndOffset - originalEndOffset
	newLength := piece.length + sizeDelta

	node.piece = Piece{
		bufferIndex: piece.bufferIndex,
		start:       piece.start,
		end:         newEnd,
		lineFeedCnt: newLineFeedCnt,
		length:      newLength,
	}

	t.updateTreeMetadata(node, sizeDelta, lfDelta)
}

func (t *PieceTree) Delete(offset, count int) {
	t.lastVisitedLine = lastVisitedLine{}

	if count <= 0 || t.root == t.sentinel {
		return
	}

	t.invalidateSearchCache(offset)

	startPos := t.nodeAt(offset)
	endPos := t.nodeAt(offset + count)
	if startPos == nil || endPos == nil {
		return
	}
	startNode := startPos.node
	endNode := endPos.node

	if startNode == endNode {
		// deletion within a single node
		startSplitPosInBuffer := t.positionInBuffer(startNode, startPos.remainder)
		endSplitPosInBuffer := t.positionInBuffer(endNode, endPos.remainder)

		// deletion at the start of the node
		if startPos.nodeStartOffset == offset {
			// deletion of the whole node
			if count == startNode.piece.length {
				t.RbDelete(startNode)
				return
			}
			t.moveNodeHead(startNode, endSplitPosInBuffer)
			return
		}

		// deletion to the end of the node
		if startPos.nodeStartOffset+startNode.piece.length == offset+count {
			t.moveNodeTail(startNode, startSplitPosInBuffer)
			return
		}

		// split into two nodes, creating a gap in between to delete the middle part
		t.splitNode(startNode, startSplitPosInBuffer, endSplitPosInBuffer)
		return
	}

	nodesToDelete := []*Node{}

	startSplitPosInBuffer := t.positionInBuffer(startNode, startPos.remainder)
	t.moveNodeTail(startNode, startSplitPosInBuffer)

	// if start node is empty after move, just delete it
	if startNode.piece.length == 0 {
		nodesToDelete = append(nodesToDelete, startNode)
	}

	endSplitPosInBuffer := t.positionInBuffer(endNode, endPos.remainder)
	t.moveNodeHead(endNode, endSplitPosInBuffer)

	if endNode.piece.length == 0 {
		nodesToDelete = append(nodesToDelete, endNode)
	}

	// delete all nodes in between
	secondNode := startNode.Next(t.sentinel)
	for secondNode != t.sentinel && secondNode != endNode {
		nodesToDelete = append(nodesToDelete, secondNode)
		secondNode = secondNode.Next(t.sentinel)
	}

	for i := range nodesToDelete {
		t.RbDelete(nodesToDelete[i])
	}
}

// insert content to the start of the given node
func (t *PieceTree) insertContentToNodeLeft(content []byte, node *Node) {
	newPieces := t.createNewPieces(content)
	for i := len(newPieces) - 1; i >= 0; i-- {
		piece := newPieces[i]
		t.insertLeft(node, piece)
	}
}

func (t *PieceTree) insertContentToNodeRight(content []byte, node *Node) {
	newPieces := t.createNewPieces(content)
	for i := range newPieces {
		piece := newPieces[i]
		t.insertRight(node, piece)
	}
}

// append content to node that is in the add buffer
func (t *PieceTree) appendToNode(node *Node, content []byte) {
	startOffset := len(t.buffers[0].content)
	lineStarts := computeLineStartsLF(content)
	for i := range lineStarts {
		lineStarts[i] += startOffset
	}
	t.buffers[0].content = append(t.buffers[0].content, content...)
	t.buffers[0].lineStarts = append(t.buffers[0].lineStarts, lineStarts[1:]...)
	endLineIndex := len(t.buffers[0].lineStarts) - 1
	endColmn := len(t.buffers[0].content) - t.buffers[0].lineStarts[endLineIndex]
	newEnd := BufferCursor{line: endLineIndex, column: endColmn}
	newLength := node.piece.length + len(content)
	oldLineFeedCnt := node.piece.lineFeedCnt
	newLineFeedCnt := oldLineFeedCnt + len(lineStarts) - 1
	lfDelta := newLineFeedCnt - oldLineFeedCnt

	node.piece = Piece{
		bufferIndex: node.piece.bufferIndex,
		start:       node.piece.start,
		end:         newEnd,
		lineFeedCnt: newLineFeedCnt,
		length:      newLength,
	}

	t.lastChangeBufferPos = newEnd
	t.updateTreeMetadata(node, len(content), lfDelta)
}

// Insert new node to the right of given node in order
func (t *PieceTree) insertRight(node *Node, piece Piece) *Node {
	z := t.newNode(piece)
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
	z := t.newNode(piece)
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
		searchCache:         newSearchCache(1),
		isBasicASCII:        true,
	}

	for i := range chunks {
		chunk := &chunks[i]
		if len(chunk.content) > 0 {
			// not really necessary since should already be computed, but just in case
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

	pieceTree.lastVisitedLine = lastVisitedLine{}
	pieceTree.computeBufferMetadata()

	return pieceTree
}

// recomputes the total line count and length of the document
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

func (t *PieceTree) invalidateSearchCache(offset int) {
	if t.searchCache != nil {
		t.searchCache.validate(offset)
	}
}

type nodePosition struct {
	node *Node
	// offset you're looking for - nodeStartOffset
	remainder int
	// nodeStartOffset is the size of all the nodes before it traversed with in order
	nodeStartOffset int
}

func (t *PieceTree) createNewPieces(content []byte) []Piece {
	// contents that are too big dont go into append buffer since itll be very slow to do operations on it
	if len(content) > MaxBufferSize {
		newPieces := []Piece{}
		for len(content) > MaxBufferSize {
			splitSize := MaxBufferSize
			split := content[:splitSize]
			content = content[splitSize:]
			lineStarts := computeLineStartsLF(split)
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
			lineStarts := computeLineStartsLF(content)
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
	lineStarts := computeLineStartsLF(content)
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
func (t *PieceTree) nodeAt(offset int) *nodePosition {
	node := t.root
	nodeStartOffset := 0
	if t.searchCache != nil {
		if entry := t.searchCache.getByOffset(offset); entry != nil {
			return &nodePosition{
				node:            entry.node,
				remainder:       offset - entry.nodeStartOffset,
				nodeStartOffset: entry.nodeStartOffset,
			}
		}
	}
	for node != t.sentinel {
		// in left subtree
		if node.sizeLeft > offset {
			node = node.left
		} else if offset <= node.sizeLeft+node.piece.length {
			// in current node
			nodeStartOffset += node.sizeLeft
			ret := &nodePosition{
				node:            node,
				remainder:       offset - node.sizeLeft,
				nodeStartOffset: nodeStartOffset,
			}
			if t.searchCache != nil {
				t.searchCache.set(cacheEntry{node: node, nodeStartOffset: nodeStartOffset})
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
func (t *PieceTree) nodeAtPosition(lineNumber, column int) *nodePosition {
	node := t.root
	nodeStartOffset := 0

	if lineNumber < 1 || lineNumber > t.lineCnt {
		return nil
	}
	if column < 1 {
		column = 1
	}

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
			ret := &nodePosition{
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
				ret := &nodePosition{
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
			ret := &nodePosition{
				node:            node,
				remainder:       min(column-1, offset),
				nodeStartOffset: nodeStartOffset,
			}
			return ret
		} else {
			// even if piece doesnt start a new line, column can still be in this piece if its less than the piece length
			if node.piece.length >= column-1 {
				nodeStartOffset = t.getNodeOffset(node)
				ret := &nodePosition{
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
func (t *PieceTree) GetOffsetAt(lineNumber, column int) int {
	if lineNumber < 1 {
		return 0
	}
	if lineNumber > t.lineCnt {
		return t.length
	}
	pos := t.nodeAtPosition(lineNumber, column)
	if pos == nil {
		return t.length
	}
	return pos.nodeStartOffset + pos.remainder
}

// gets line number and column at given offset
func (t *PieceTree) GetPositionAt(offset int) Position {
	if offset < 0 {
		offset = 0
	}
	if offset > t.length {
		offset = t.length
	}
	node := t.root
	lfCnt := 0
	originalOffset := offset

	for node != t.sentinel {
		if node.sizeLeft != 0 && offset <= node.sizeLeft {
			node = node.left
		} else if offset <= node.sizeLeft+node.piece.length {
			relativeLine, column := t.getIndexOf(node, offset-node.sizeLeft)
			lfCnt += node.lfLeft + relativeLine
			// in the first line of the piece, could be in the middle of the line, need to look up previous lines to see where the line starts
			if relativeLine == 0 {
				lineStartOffset := t.GetOffsetAt(lfCnt+1, 1)
				column = originalOffset - lineStartOffset
			}

			return Position{Line: lfCnt + 1, Column: column + 1}
		} else {
			offset -= node.sizeLeft + node.piece.length
			lfCnt += node.lfLeft + node.piece.lineFeedCnt
			// last node
			if node.right == t.sentinel {
				lineStartOffset := t.GetOffsetAt(lfCnt+1, 1)
				// originalOffset - offset since originalOffset could be > than document length, this keeps column within bounds
				column := originalOffset - offset - lineStartOffset
				return Position{Line: lfCnt + 1, Column: column + 1}
			} else {
				node = node.right
			}
		}
	}

	return Position{Line: 1, Column: 1}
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
	if piece.lineFeedCnt == 0 {
		return BufferCursor{line: piece.start.line, column: piece.start.column + remainder}
	}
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

// appends the content of node from start to end offsets to dst
func (t *PieceTree) appendNodeRange(dst []byte, node *Node, start, end int) []byte {
	if start < 0 {
		start = 0
	}
	if end > node.piece.length {
		end = node.piece.length
	}
	if end < start {
		return dst
	}
	buffer := t.buffers[node.piece.bufferIndex].content
	startOffset := t.offsetInBuffer(node.piece.bufferIndex, node.piece.start)
	return append(dst, buffer[startOffset+start:startOffset+end]...)
}

// gets line content at given line number, strips line ends
func (t *PieceTree) GetLineContent(lineNumber int) []byte {
	if lineNumber < 1 || lineNumber > t.lineCnt {
		return []byte{}
	}
	if t.lastVisitedLine.lineNum == lineNumber {
		return t.lastVisitedLine.value
	}

	t.lastVisitedLine.lineNum = lineNumber

	trimEOL := 1
	// Last line does not have EOL to trim
	if lineNumber == t.lineCnt {
		trimEOL = 0
	}
	// Reset length but keep capacity
	t.lastVisitedLine.value = t.GetLineRawContent(lineNumber, trimEOL)

	return t.lastVisitedLine.value
}

// gets raw line content, trimEOL indicates how many bytes to trim from the end of the line (0 = no trim, 1 = trim \n, 2 = trim \r\n)
func (t *PieceTree) GetLineRawContent(lineNumber int, trimEOL int) []byte {
	if lineNumber < 1 || lineNumber > t.lineCnt {
		return []byte{}
	}
	node := t.root
	ret := []byte{}
	if t.searchCache != nil {
		if cache := t.searchCache.getByLine(lineNumber); cache != nil {
			node = cache.node
			prevOffset := t.getLineEndOffset(node, lineNumber-cache.nodeStartLineNumber-1)
			if cache.nodeStartLineNumber+node.piece.lineFeedCnt == lineNumber {
				ret = t.appendNodeRange(ret, node, prevOffset, node.piece.length)
			} else {
				offset := t.getLineEndOffset(node, lineNumber-cache.nodeStartLineNumber)
				capSize := max(offset-prevOffset-trimEOL, 0)
				ret = make([]byte, 0, capSize)
				return t.appendNodeRange(ret, node, prevOffset, offset-trimEOL)
			}
		} else {
			nodeStartOffset := 0
			originalLineNumber := lineNumber
			for node != t.sentinel {
				if node.left != t.sentinel && lineNumber-1 <= node.lfLeft {
					node = node.left
				} else if lineNumber-1 < node.lfLeft+node.piece.lineFeedCnt {
					index := lineNumber - (node.lfLeft + 1)
					prevOffset := t.getLineEndOffset(node, index-1)
					offset := t.getLineEndOffset(node, index)
					nodeStartOffset += node.sizeLeft
					if t.searchCache != nil {
						t.searchCache.set(cacheEntry{node: node, nodeStartOffset: nodeStartOffset, nodeStartLineNumber: originalLineNumber - (lineNumber - 1 - node.lfLeft)})
					}
					capSize := max(offset-prevOffset-trimEOL, 0)
					ret = make([]byte, 0, capSize)
					return t.appendNodeRange(ret, node, prevOffset, offset-trimEOL)
				} else if lineNumber-1 == node.lfLeft+node.piece.lineFeedCnt {
					index := lineNumber - (node.lfLeft + 1)
					prevOffset := t.getLineEndOffset(node, index-1)

					ret = t.appendNodeRange(ret, node, prevOffset, node.piece.length)
					break
				} else {
					lineNumber -= node.lfLeft + node.piece.lineFeedCnt
					nodeStartOffset += node.sizeLeft + node.piece.length
					node = node.right
				}
			}
		}
	}

	node = node.Next(t.sentinel)

	for node != t.sentinel {
		if node.piece.lineFeedCnt > 0 {
			firstLineEndOffset := t.getLineEndOffset(node, 0)
			ret = t.appendNodeRange(ret, node, 0, firstLineEndOffset-trimEOL)
			return ret
		} else {
			ret = t.appendNodeRange(ret, node, 0, node.piece.length)
		}
		node = node.Next(t.sentinel)
	}

	return ret
}

func (t *PieceTree) GetValueInRange(r Range) []byte {
	if r.StartLineNumber == r.EndLineNumber && r.StartColumn == r.EndColumn {
		return []byte{}
	}

	startPos := t.nodeAtPosition(r.StartLineNumber, r.StartColumn)
	endPos := t.nodeAtPosition(r.EndLineNumber, r.EndColumn)
	if startPos == nil || endPos == nil {
		return []byte{}
	}

	return t.getContentBetweenNodes(startPos, endPos)
}

func (t *PieceTree) GetLineCount() int {
	return t.lineCnt
}

func (t *PieceTree) GetLength() int {
	return t.length
}

func (t *PieceTree) GetLineLength(lineNumber int) int {
	if lineNumber < 1 || lineNumber > t.lineCnt {
		return 0
	}
	if lineNumber == t.lineCnt {
		startOffset := t.GetOffsetAt(lineNumber, 1)
		return t.length - startOffset
	}
	startOffset := t.GetOffsetAt(lineNumber, 1)
	endOffset := t.GetOffsetAt(lineNumber+1, 1)
	if endOffset < startOffset+1 {
		return 0
	}
	return endOffset - startOffset - 1
}

func (t *PieceTree) GetOutputEOL() EOLType {
	return t.outputEOL
}

func (t *PieceTree) SetOutputEOL(eol EOLType) {
	t.outputEOL = eol
}

func (t *PieceTree) WriteToFile(path string, preserveBOM bool) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	writer := bufio.NewWriter(f)
	if preserveBOM && len(t.bom) > 0 {
		if _, err := writer.Write(t.bom); err != nil {
			return err
		}
	}

	snapshot := t.CreateSnapshot(t.outputEOL)
	for {
		chunk, ok := snapshot.Read()
		if !ok {
			break
		}
		if _, err := writer.Write(chunk); err != nil {
			return err
		}
	}

	return writer.Flush()
}

func (t *PieceTree) GetBOM() []byte {
	if len(t.bom) == 0 {
		return nil
	}
	return t.bom
}

func (t *PieceTree) IsBasicASCII() bool {
	return t.isBasicASCII
}

func (t *PieceTree) GetLinesRawContent() []byte {
	ret := make([]byte, 0, t.length)
	node := leftMost(t.root, t.sentinel)
	for node != t.sentinel {
		ret = t.appendNodeRange(ret, node, 0, node.piece.length)
		node = node.Next(t.sentinel)
	}
	return ret
}

func (t *PieceTree) getPieceContent(piece Piece) []byte {
	buffer := t.buffers[piece.bufferIndex].content
	startOffset := t.offsetInBuffer(piece.bufferIndex, piece.start)
	endOffset := t.offsetInBuffer(piece.bufferIndex, piece.end)
	return buffer[startOffset:endOffset]
}

func (t *PieceTree) GetLineCharCode(lineNumber, index int) int {
	if index < 0 {
		return 0
	}
	pos := t.nodeAtPosition(lineNumber, index+1)
	return t.getCharCodeAtPos(pos)
}

func (t *PieceTree) GetCharCode(offset int) int {
	if offset < 0 {
		offset = 0
	}
	if offset > t.length {
		offset = t.length
	}
	pos := t.nodeAt(offset)
	return t.getCharCodeAtPos(pos)
}

func (t *PieceTree) getCharCodeAtPos(pos *nodePosition) int {
	if pos == nil || pos.node == nil || pos.node == t.sentinel {
		return 0
	}
	if pos.remainder == pos.node.piece.length {
		// char we want to get is at the head of next node
		next := pos.node.Next(t.sentinel)
		if next == t.sentinel {
			return 0
		}
		buffer := t.buffers[next.piece.bufferIndex].content
		startOffset := t.offsetInBuffer(next.piece.bufferIndex, next.piece.start)
		if startOffset < 0 || startOffset >= len(buffer) {
			return 0
		}
		return int(buffer[startOffset])
	}

	buffer := t.buffers[pos.node.piece.bufferIndex].content
	startOffset := t.offsetInBuffer(pos.node.piece.bufferIndex, pos.node.piece.start)
	target := startOffset + pos.remainder
	if target < 0 || target >= len(buffer) {
		return 0
	}
	return int(buffer[target])
}

// gets the byte content between two node positions
func (t *PieceTree) getContentBetweenNodes(startPosition, endPosition *nodePosition) []byte {
	if startPosition.node == endPosition.node {
		node := startPosition.node
		capacity := max(endPosition.remainder-startPosition.remainder, 0)
		ret := make([]byte, 0, capacity)
		return t.appendNodeRange(ret, node, startPosition.remainder, endPosition.remainder)
	}

	// content spans multiple nodes/pieces
	x := startPosition.node
	capacity := max((endPosition.nodeStartOffset+endPosition.remainder)-(startPosition.nodeStartOffset+startPosition.remainder), 0)
	ret := make([]byte, 0, capacity)
	ret = t.appendNodeRange(ret, x, startPosition.remainder, x.piece.length)

	node := x.Next(t.sentinel)

	for node != t.sentinel {
		if node == endPosition.node {
			// found node were stopping at, append content from start of that node to end remainder
			ret = t.appendNodeRange(ret, node, 0, endPosition.remainder)
			break
		} else {
			// append whole node content
			ret = t.appendNodeRange(ret, node, 0, node.piece.length)
		}

		node = node.Next(t.sentinel)
	}

	return ret
}
