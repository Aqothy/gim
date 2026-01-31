package buffer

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
