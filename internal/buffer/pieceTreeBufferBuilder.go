package buffer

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
