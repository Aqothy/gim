package buffer

type cacheEntry struct {
	node                *Node
	nodeStartOffset     int
	nodeStartLineNumber int
}

type searchCache struct {
	limit   int
	entries []cacheEntry
}

func newSearchCache(limit int) *searchCache {
	return &searchCache{limit: limit}
}

// getByOffset finds a cached entry containing the given byte offset.
// Returns nil if no entry contains the offset.
func (c *searchCache) getByOffset(offset int) *cacheEntry {
	for i := len(c.entries) - 1; i >= 0; i-- {
		entry := &c.entries[i]
		if entry.node == nil {
			continue
		}
		if entry.nodeStartOffset <= offset && offset <= entry.nodeStartOffset+entry.node.piece.length {
			return entry
		}
	}
	return nil
}

// getByLine finds a cached entry containing the given line number.
// Returns nil if no entry contains the line or if line metadata is missing.
func (c *searchCache) getByLine(lineNumber int) *cacheEntry {
	for i := len(c.entries) - 1; i >= 0; i-- {
		entry := &c.entries[i]
		if entry.node == nil || entry.nodeStartLineNumber == 0 {
			continue
		}
		if entry.nodeStartLineNumber < lineNumber && lineNumber <= entry.nodeStartLineNumber+entry.node.piece.lineFeedCnt {
			return entry
		}
	}
	return nil
}

// set adds or updates a cache entry.
func (c *searchCache) set(entry cacheEntry) {
	if c.limit <= 0 {
		return
	}
	if len(c.entries) >= c.limit {
		// Shift entries left to avoid slice header leakage
		copy(c.entries, c.entries[1:])
		c.entries[len(c.entries)-1] = entry
		return
	}
	c.entries = append(c.entries, entry)
}

func (c *searchCache) validate(offset int) {
	if len(c.entries) == 0 {
		return
	}
	filtered := c.entries[:0]
	for _, entry := range c.entries {
		// node is deleted
		if entry.node == nil || entry.node.parent == nil {
			continue
		}
		// node is on or after the offset
		if entry.nodeStartOffset >= offset {
			continue
		}
		filtered = append(filtered, entry)
	}
	c.entries = filtered
}
