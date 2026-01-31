package buffer

import (
	"bytes"
	"math/rand"
	"strings"
	"testing"
)

const testAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ\n"

func randomChar(rng *rand.Rand) byte {
	return testAlphabet[rng.Intn(len(testAlphabet))]
}

func randomStr(rng *rand.Rand, length int) string {
	if length <= 0 {
		return ""
	}
	buf := make([]byte, length)
	for i := range buf {
		buf[i] = randomChar(rng)
	}
	return string(buf)
}

func normalizeLF(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return text
}

func splitLinesLF(text string) []string {
	lines := []string{}
	start := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			lines = append(lines, text[start:i])
			start = i + 1
		}
	}
	lines = append(lines, text[start:])
	return lines
}

func trimLineFeed(text string) string {
	if text == "" {
		return text
	}
	if len(text) == 1 {
		if text[0] == '\n' {
			return ""
		}
		return text
	}
	if text[len(text)-1] == '\n' {
		return text[:len(text)-1]
	}
	return text
}

func insertString(text string, pos int, insert string) string {
	return text[:pos] + insert + text[pos:]
}

func deleteString(text string, pos, length int) string {
	return text[:pos] + text[pos+length:]
}

func createPieceTree(chunks []string) *PieceTree {
	builder := NewPiecetreeBufferBuilder()
	for _, chunk := range chunks {
		builder.AcceptChunk([]byte(chunk))
	}
	return builder.Finish()
}

func testLinesContent(t *testing.T, str string, tree *PieceTree) {
	t.Helper()
	lines := splitLinesLF(str)
	if got := tree.GetLineCount(); got != len(lines) {
		t.Fatalf("expected line count %d, got %d", len(lines), got)
	}
	if got := string(tree.GetLinesRawContent()); got != str {
		t.Fatalf("expected raw content %q, got %q", str, got)
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if got := string(tree.GetLineContent(i + 1)); got != line {
			t.Fatalf("line %d expected %q, got %q", i+1, line, got)
		}
		endColumn := len(line) + 1
		if i != len(lines)-1 {
			endColumn = len(line) + 2
		}
		value := string(tree.GetValueInRange(Range{
			StartLineNumber: i + 1,
			StartColumn:     1,
			EndLineNumber:   i + 1,
			EndColumn:       endColumn,
		}))
		if got := trimLineFeed(value); got != line {
			t.Fatalf("line %d expected %q, got %q", i+1, line, got)
		}
	}
}

func testLineStarts(t *testing.T, str string, tree *PieceTree) {
	t.Helper()
	lineStarts := []int{0}
	for i := 0; i < len(str); i++ {
		if str[i] == '\n' {
			lineStarts = append(lineStarts, i+1)
		}
	}
	for i := 0; i < len(lineStarts); i++ {
		pos := tree.GetPositionAt(lineStarts[i])
		if pos.Line != i+1 || pos.Column != 1 {
			t.Fatalf("offset %d expected position %d:1, got %d:%d", lineStarts[i], i+1, pos.Line, pos.Column)
		}
		if got := tree.GetOffsetAt(i+1, 1); got != lineStarts[i] {
			t.Fatalf("line %d expected offset %d, got %d", i+1, lineStarts[i], got)
		}
	}
	for i := 1; i < len(lineStarts); i++ {
		pos := tree.GetPositionAt(lineStarts[i] - 1)
		if got := tree.GetOffsetAt(pos.Line, pos.Column); got != lineStarts[i]-1 {
			t.Fatalf("expected offset %d, got %d", lineStarts[i]-1, got)
		}
	}
}

func depth(t *testing.T, node, sentinel *Node) int {
	t.Helper()
	if node == sentinel {
		return 1
	}
	left := depth(t, node.left, sentinel)
	right := depth(t, node.right, sentinel)
	if left != right {
		t.Fatalf("black depth mismatch")
	}
	if node.color == black {
		return left + 1
	}
	return left
}

func assertValidNode(t *testing.T, node, sentinel *Node) (int, int) {
	t.Helper()
	if node == sentinel {
		return 0, 0
	}
	if node.color == red {
		if node.left.color != black || node.right.color != black {
			t.Fatalf("red node has non-black child")
		}
	}
	leftSize, leftLF := assertValidNode(t, node.left, sentinel)
	if leftLF != node.lfLeft {
		t.Fatalf("expected lfLeft %d, got %d", leftLF, node.lfLeft)
	}
	if leftSize != node.sizeLeft {
		t.Fatalf("expected sizeLeft %d, got %d", leftSize, node.sizeLeft)
	}
	rightSize, rightLF := assertValidNode(t, node.right, sentinel)
	return node.sizeLeft + node.piece.length + rightSize, node.lfLeft + node.piece.lineFeedCnt + rightLF
}

func assertTreeInvariants(t *testing.T, tree *PieceTree) {
	t.Helper()
	sentinel := tree.sentinel
	if sentinel.color != black {
		t.Fatalf("sentinel is not black")
	}
	if sentinel.parent != sentinel || sentinel.left != sentinel || sentinel.right != sentinel {
		t.Fatalf("sentinel links are invalid")
	}
	if sentinel.sizeLeft != 0 || sentinel.lfLeft != 0 {
		t.Fatalf("sentinel metadata not zero")
	}
	if tree.root == sentinel {
		return
	}
	if tree.root.color != black {
		t.Fatalf("root is not black")
	}
	depth(t, tree.root.left, sentinel)
	depth(t, tree.root.right, sentinel)
	assertValidNode(t, tree.root, sentinel)
}

func snapshotText(snapshot *Snapshot) []byte {
	var out []byte
	for {
		chunk, ok := snapshot.Read()
		if !ok {
			break
		}
		out = append(out, chunk...)
	}
	return out
}

func TestPieceTreeInsertDelete(t *testing.T) {
	tree := createPieceTree([]string{"This is a document with some text."})
	tree.Insert(34, []byte("This is some more text to insert at offset 34."))
	if got := string(tree.GetLinesRawContent()); got != "This is a document with some text.This is some more text to insert at offset 34." {
		t.Fatalf("unexpected content: %q", got)
	}
	tree.Delete(42, 5)
	if got := string(tree.GetLinesRawContent()); got != "This is a document with some text.This is more text to insert at offset 34." {
		t.Fatalf("unexpected content: %q", got)
	}
	assertTreeInvariants(t, tree)
}

func TestPieceTreeMoreInsertsDeletes(t *testing.T) {
	tree := createPieceTree([]string{""})
	tree.Insert(0, []byte("AAA"))
	if got := string(tree.GetLinesRawContent()); got != "AAA" {
		t.Fatalf("unexpected content: %q", got)
	}
	tree.Insert(0, []byte("BBB"))
	if got := string(tree.GetLinesRawContent()); got != "BBBAAA" {
		t.Fatalf("unexpected content: %q", got)
	}
	tree.Insert(6, []byte("CCC"))
	if got := string(tree.GetLinesRawContent()); got != "BBBAAACCC" {
		t.Fatalf("unexpected content: %q", got)
	}
	tree.Insert(5, []byte("DDD"))
	if got := string(tree.GetLinesRawContent()); got != "BBBAADDDACCC" {
		t.Fatalf("unexpected content: %q", got)
	}

	tree = createPieceTree([]string{"012345678"})
	tree.Delete(8, 1)
	if got := string(tree.GetLinesRawContent()); got != "01234567" {
		t.Fatalf("unexpected content: %q", got)
	}
	tree.Delete(0, 1)
	if got := string(tree.GetLinesRawContent()); got != "1234567" {
		t.Fatalf("unexpected content: %q", got)
	}
	tree.Delete(5, 1)
	if got := string(tree.GetLinesRawContent()); got != "123457" {
		t.Fatalf("unexpected content: %q", got)
	}
	tree.Delete(5, 1)
	if got := string(tree.GetLinesRawContent()); got != "12345" {
		t.Fatalf("unexpected content: %q", got)
	}
	tree.Delete(0, 5)
	if got := string(tree.GetLinesRawContent()); got != "" {
		t.Fatalf("unexpected content: %q", got)
	}
	assertTreeInvariants(t, tree)
}

func TestPieceTreePrefixSum(t *testing.T) {
	tree := createPieceTree([]string{"1\n2\n3\n4"})
	if got := tree.GetLineCount(); got != 4 {
		t.Fatalf("expected line count 4, got %d", got)
	}
	cases := []struct {
		offset int
		line   int
		col    int
	}{
		{0, 1, 1},
		{1, 1, 2},
		{2, 2, 1},
		{3, 2, 2},
		{4, 3, 1},
		{5, 3, 2},
		{6, 4, 1},
	}
	for _, c := range cases {
		pos := tree.GetPositionAt(c.offset)
		if pos.Line != c.line || pos.Column != c.col {
			t.Fatalf("offset %d expected %d:%d, got %d:%d", c.offset, c.line, c.col, pos.Line, pos.Column)
		}
		if got := tree.GetOffsetAt(c.line, c.col); got != c.offset {
			t.Fatalf("line %d col %d expected %d, got %d", c.line, c.col, c.offset, got)
		}
	}
	assertTreeInvariants(t, tree)
}

func TestPieceTreeInsertDeleteLineMapping(t *testing.T) {
	base := "a\nb\nc\nde"

	tree := createPieceTree([]string{base})
	tree.Insert(7, []byte("fh\ni\njk"))
	if got := tree.GetLineCount(); got != 6 {
		t.Fatalf("expected line count 6, got %d", got)
	}
	posCases := []struct {
		offset int
		line   int
		col    int
	}{
		{6, 4, 1},
		{7, 4, 2},
		{8, 4, 3},
		{9, 4, 4},
		{12, 6, 1},
		{13, 6, 2},
		{14, 6, 3},
	}
	for _, c := range posCases {
		pos := tree.GetPositionAt(c.offset)
		if pos.Line != c.line || pos.Column != c.col {
			t.Fatalf("offset %d expected %d:%d, got %d:%d", c.offset, c.line, c.col, pos.Line, pos.Column)
		}
	}

	tree = createPieceTree([]string{"a\nb\nc\ndefh\ni\njk"})
	tree.Delete(7, 2)
	if got := string(tree.GetLinesRawContent()); got != "a\nb\nc\ndh\ni\njk" {
		t.Fatalf("unexpected content: %q", got)
	}
	if got := tree.GetLineCount(); got != 6 {
		t.Fatalf("expected line count 6, got %d", got)
	}
	posCases = []struct {
		offset int
		line   int
		col    int
	}{
		{6, 4, 1},
		{7, 4, 2},
		{8, 4, 3},
		{9, 5, 1},
		{11, 6, 1},
		{12, 6, 2},
		{13, 6, 3},
	}
	for _, c := range posCases {
		pos := tree.GetPositionAt(c.offset)
		if pos.Line != c.line || pos.Column != c.col {
			t.Fatalf("offset %d expected %d:%d, got %d:%d", c.offset, c.line, c.col, pos.Line, pos.Column)
		}
	}
	assertTreeInvariants(t, tree)
}

func TestPieceTreeGetValueInRange(t *testing.T) {
	tree := createPieceTree([]string{"a\nb\nc\nde"})
	tree.Insert(8, []byte("fh\ni\njk"))
	tree.Delete(7, 2)

	if got := string(tree.GetValueInRange(Range{StartLineNumber: 1, StartColumn: 1, EndLineNumber: 1, EndColumn: 3})); got != "a\n" {
		t.Fatalf("expected %q, got %q", "a\n", got)
	}
	if got := string(tree.GetValueInRange(Range{StartLineNumber: 2, StartColumn: 1, EndLineNumber: 2, EndColumn: 3})); got != "b\n" {
		t.Fatalf("expected %q, got %q", "b\n", got)
	}
	if got := string(tree.GetValueInRange(Range{StartLineNumber: 3, StartColumn: 1, EndLineNumber: 3, EndColumn: 3})); got != "c\n" {
		t.Fatalf("expected %q, got %q", "c\n", got)
	}
	if got := string(tree.GetValueInRange(Range{StartLineNumber: 4, StartColumn: 1, EndLineNumber: 4, EndColumn: 4})); got != "dh\n" {
		t.Fatalf("expected %q, got %q", "dh\n", got)
	}
	if got := string(tree.GetValueInRange(Range{StartLineNumber: 5, StartColumn: 1, EndLineNumber: 5, EndColumn: 3})); got != "i\n" {
		t.Fatalf("expected %q, got %q", "i\n", got)
	}
	if got := string(tree.GetValueInRange(Range{StartLineNumber: 6, StartColumn: 1, EndLineNumber: 6, EndColumn: 3})); got != "jk" {
		t.Fatalf("expected %q, got %q", "jk", got)
	}
	assertTreeInvariants(t, tree)
}

func TestPieceTreeLineContent(t *testing.T) {
	tree := createPieceTree([]string{"1"})
	if got := string(tree.GetLineRawContent(1, 0)); got != "1" {
		t.Fatalf("expected %q, got %q", "1", got)
	}
	tree.Insert(1, []byte("2"))
	if got := string(tree.GetLineRawContent(1, 0)); got != "12" {
		t.Fatalf("expected %q, got %q", "12", got)
	}

	tree = createPieceTree([]string{"1\n2\n3\n4"})
	if got := string(tree.GetLineRawContent(1, 0)); got != "1\n" {
		t.Fatalf("expected %q, got %q", "1\n", got)
	}
	if got := string(tree.GetLineRawContent(2, 0)); got != "2\n" {
		t.Fatalf("expected %q, got %q", "2\n", got)
	}
	if got := string(tree.GetLineRawContent(3, 0)); got != "3\n" {
		t.Fatalf("expected %q, got %q", "3\n", got)
	}
	if got := string(tree.GetLineRawContent(4, 0)); got != "4" {
		t.Fatalf("expected %q, got %q", "4", got)
	}
	assertTreeInvariants(t, tree)
}

func TestPieceTreeLineLength(t *testing.T) {
	tree := createPieceTree([]string{"ab\ncde\nf"})
	if got := tree.GetLineLength(1); got != 2 {
		t.Fatalf("expected line length 2, got %d", got)
	}
	if got := tree.GetLineLength(2); got != 3 {
		t.Fatalf("expected line length 3, got %d", got)
	}
	if got := tree.GetLineLength(3); got != 1 {
		t.Fatalf("expected line length 1, got %d", got)
	}
}

func TestPieceTreeCharCode(t *testing.T) {
	tree := createPieceTree([]string{"LINE1\nline2"})
	cases := []struct {
		line  int
		index int
		want  byte
	}{
		{1, 0, 'L'},
		{1, 1, 'I'},
		{1, 2, 'N'},
		{1, 3, 'E'},
		{1, 4, '1'},
		{1, 5, '\n'},
		{2, 0, 'l'},
		{2, 1, 'i'},
		{2, 2, 'n'},
		{2, 3, 'e'},
		{2, 4, '2'},
	}
	for _, c := range cases {
		if got := tree.GetLineCharCode(c.line, c.index); got != int(c.want) {
			t.Fatalf("line %d index %d expected %q, got %q", c.line, c.index, c.want, rune(got))
		}
	}

	charCases := []struct {
		offset int
		want   byte
	}{
		{0, 'L'},
		{4, '1'},
		{5, '\n'},
		{6, 'l'},
	}
	for _, c := range charCases {
		if got := tree.GetCharCode(c.offset); got != int(c.want) {
			t.Fatalf("offset %d expected %q, got %q", c.offset, c.want, rune(got))
		}
	}
}

func TestPieceTreeSnapshotAndBOM(t *testing.T) {
	builder := NewPiecetreeBufferBuilder()
	bom := []byte{0xEF, 0xBB, 0xBF}
	builder.AcceptChunk(append(append([]byte{}, bom...), []byte("a\nb")...))
	tree := builder.Finish()
	if got := tree.GetBOM(); !bytes.Equal(got, bom) {
		t.Fatalf("expected BOM %v, got %v", bom, got)
	}

	snapshot := tree.CreateSnapshot(LF)
	if got := snapshotText(snapshot); string(got) != "a\nb" {
		t.Fatalf("expected snapshot without BOM, got %q", string(got))
	}

	snapshot = tree.CreateSnapshot(CRLF)
	if got := snapshotText(snapshot); string(got) != "a\r\nb\r\n" {
		t.Fatalf("expected snapshot with CRLF, got %q", string(got))
	}

	builder = NewPiecetreeBufferBuilder()
	builder.AcceptChunk(bom)
	tree = builder.Finish()
	snapshot = tree.CreateSnapshot(LF)
	if got := snapshotText(snapshot); !bytes.Equal(got, []byte{}) {
		t.Fatalf("expected empty snapshot for BOM-only file, got %q", string(got))
	}
}

func TestPieceTreeIsBasicASCII(t *testing.T) {
	tree := createPieceTree([]string{"abc\nDEF"})
	if !tree.IsBasicASCII() {
		t.Fatalf("expected basic ASCII")
	}

	tree.Insert(0, []byte("😀"))
	if tree.IsBasicASCII() {
		t.Fatalf("expected non-ASCII after emoji insert")
	}

	tree = createPieceTree([]string{"hello😀"})
	if tree.IsBasicASCII() {
		t.Fatalf("expected non-ASCII for emoji content")
	}
}

func TestPieceTreeNormalizationOnInsert(t *testing.T) {
	tree := createPieceTree([]string{""})
	tree.Insert(0, []byte("a\r\nb\rc"))
	if got := string(tree.GetLinesRawContent()); got != "a\nb\nc" {
		t.Fatalf("expected normalized LF, got %q", got)
	}
}

func TestPieceTreeNormalizationOnLoad(t *testing.T) {
	builder := NewPiecetreeBufferBuilder()
	builder.AcceptChunk([]byte("a\r\nb\r"))
	tree := builder.Finish()
	if got := string(tree.GetLinesRawContent()); got != "a\nb\n" {
		t.Fatalf("expected normalized LF, got %q", got)
	}
	if got := tree.GetOutputEOL(); got != CRLF {
		t.Fatalf("expected output EOL CRLF, got %q", got)
	}
}

func TestPieceTreeGetTextForSave(t *testing.T) {
	builder := NewPiecetreeBufferBuilder()
	builder.AcceptChunk([]byte("a\r\nb\r\n"))
	tree := builder.Finish()
	if got := string(tree.GetLinesRawContent()); got != "a\nb\n" {
		t.Fatalf("expected normalized content, got %q", got)
	}
	if got := string(tree.GetTextForSave(false)); got != "a\r\nb\r\n" {
		t.Fatalf("expected CRLF save, got %q", got)
	}

	bom := []byte{0xEF, 0xBB, 0xBF}
	builder = NewPiecetreeBufferBuilder()
	builder.AcceptChunk(append(append([]byte{}, bom...), []byte("a\nb")...))
	tree = builder.Finish()
	tree.SetOutputEOL(LF)
	if got := tree.GetTextForSave(true); !bytes.Equal(got, append(bom, []byte("a\nb")...)) {
		t.Fatalf("expected BOM preserved on save")
	}
}

func TestPieceTreeRandomInsertDelete(t *testing.T) {
	rng := rand.New(rand.NewSource(0))
	str := ""
	tree := createPieceTree([]string{str})

	for i := 0; i < 200; i++ {
		if rng.Float64() < 0.6 {
			text := randomStr(rng, rng.Intn(20))
			pos := rng.Intn(len(str) + 1)
			tree.Insert(pos, []byte(text))
			str = insertString(str, pos, text)
		} else {
			if len(str) == 0 {
				continue
			}
			pos := rng.Intn(len(str))
			length := rng.Intn(10)
			if length > len(str)-pos {
				length = len(str) - pos
			}
			tree.Delete(pos, length)
			str = deleteString(str, pos, length)
		}
	}

	if got := string(tree.GetLinesRawContent()); got != str {
		t.Fatalf("unexpected content: %q", got)
	}
	testLineStarts(t, str, tree)
	testLinesContent(t, str, tree)
	assertTreeInvariants(t, tree)
}
