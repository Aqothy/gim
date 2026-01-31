package buffer

func isBasicASCIIBytes(content []byte) bool {
	for _, b := range content {
		// Allow tab, LF, CR, and printable ASCII characters (0x20 to 0x7E)
		if b == '\t' || b == '\n' || b == '\r' || (b >= 0x20 && b <= 0x7E) {
			continue
		}
		return false
	}
	return true
}
