package buffer

type nodeColor bool

const (
	red   nodeColor = true
	black nodeColor = false
)

// Node holds a piece from a buffer
type Node struct {
	color               nodeColor
	left, right, parent *Node

	// each node holds a piece of text from a buffer
	piece Piece
	// need to store metadata to find position quickly, use these instead of key like normal rbtree
	sizeLeft int // byte size of left subtree
	lfLeft   int // line feed cnt of of the left subtree
}

// info about last visited line
type lastVisitedLine struct {
	// last visited line num
	lineNum int
	// last visited line's content
	value []byte
}

const MaxBufferSize = 1024 * 64 // 64KB

type EOLType string

const (
	CR   EOLType = "\r"
	LF   EOLType = "\n"
	CRLF EOLType = "\r\n"
)

type PieceTree struct {
	root *Node
	// sentinel node represents nil leaves (black) and self-links to avoid nil checks
	sentinel *Node
	// 0th buffer is append buffer, other buffers are read-only
	buffers []Buffer
	lineCnt int
	// length of the document in bytes
	length int
	// EOl used to write the document back to disk
	outputEOL EOLType
	// BufferCursor of last piece of text was changed
	lastChangeBufferPos BufferCursor
	// tree node search cache
	searchCache *searchCache
	// last visited line num and its content, used to speed up line-based access
	lastVisitedLine lastVisitedLine
	bom             []byte
	isBasicASCII    bool
}

// Cursor position in the raw buffer, not the document the user sees
type BufferCursor struct {
	// line num in the cur buffer
	line int
	// column num in the cur line
	column int
}

// Piece references a segment of text in a buffer, it holds the start and end cursor positions in the buffer, not the actual text
type Piece struct {
	// which piece this buffer belongs, buffers can have multiple pieces
	bufferIndex int
	start       BufferCursor
	end         BufferCursor
	length      int
	lineFeedCnt int
}

type Buffer struct {
	content []byte
	// byte offset of the start of each line in the buffer
	lineStarts []int
}

type Position struct {
	Line   int
	Column int
}

type Range struct {
	StartLineNumber int
	StartColumn     int
	EndLineNumber   int
	EndColumn       int
}
