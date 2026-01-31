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
	CR   EOLType = "\r"   // Carriage Return (old Mac, CR)
	LF   EOLType = "\n"   // Line Feed (Unix, Linux, macOS)
	CRLF EOLType = "\r\n" // CR+LF (Windows, DOS)
)

// TrimEOL modes for content retrieval
const (
	TrimEOLNone = 0 // Include EOL characters
	TrimEOLEnd  = 1 // Trim EOL at end only
	TrimEOLBoth = 2 // Trim EOL at both ends
)

const SearchCacheSize = 1

type PieceTree struct {
	root *Node
	// Sentinel node represents nil leaves (black) and self-links to avoid nil checks
	sentinel *Node
	// Buffers: [0]=append buffer (mutable), [1+]=original chunks (immutable)
	buffers []Buffer
	lineCnt int
	// Total document length in bytes
	length int
	// EOL format used when writing document to disk
	outputEOL EOLType
	// BufferCursor at end of last modified piece (for append optimization)
	lastChangeBufferPos BufferCursor
	// LRU cache for node lookups to avoid O(log n) tree traversals
	searchCache *searchCache
	// Single-entry cache for most recently accessed line
	lastVisitedLine lastVisitedLine
	bom             []byte // UTF-8 BOM (0xEF 0xBB 0xBF) if present
	isBasicASCII    bool   // True if all content is printable ASCII
}

// BufferCursor represents a position in a raw buffer (not a document position).
//
// Important distinction:
//   - BufferCursor: Internal coordinates within a specific buffer
//   - Position: User-facing coordinates in the logical document
//
// A BufferCursor's line/column are relative to the start of its buffer,
// while a Position's line/column are relative to the document start.
type BufferCursor struct {
	// line num in the cur buffer
	line int
	// column num in the cur line (byte offset from line start)
	column int
}

// Piece references a segment of text within a buffer.
// Immutable: Once created, pieces are never modified
// Multiple pieces can reference different segments of the same buffer
type Piece struct {
	// which buffer this piece belongs to
	bufferIndex int
	start       BufferCursor // Start position in buffer (inclusive)
	end         BufferCursor // End position in buffer (exclusive)
	length      int          // Cached byte length (end - start)
	lineFeedCnt int          // Cached line feed count in this piece
}

type Buffer struct {
	content []byte
	// byte offset of the start of each line in the buffer
	lineStarts []int
}

// Position represents a 1-indexed position in the logical document.
// Line 1, Column 1 is the start of the document.
type Position struct {
	Line   int
	Column int
}

// Range represents a text selection in the document (1-indexed, inclusive).
type Range struct {
	StartLineNumber int
	StartColumn     int
	EndLineNumber   int
	EndColumn       int
}
