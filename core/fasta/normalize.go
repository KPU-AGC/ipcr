package fasta

import "bytes"

// appendNormalizedSeqLine appends line in upper case with U written as T, so that
// RNA references (such as rRNA databases) match DNA primers.
func appendNormalizedSeqLine(dst, line []byte) []byte {
	base := len(dst)
	dst = append(dst, bytes.TrimSpace(line)...)
	for i, b := range dst[base:] {
		if b >= 'a' && b <= 'z' {
			b -= 'a' - 'A'
			dst[base+i] = b
		}
		if b == 'U' {
			dst[base+i] = 'T'
		}
	}
	return dst
}
