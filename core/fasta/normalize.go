package fasta

import "bytes"

func appendNormalizedSeqLine(dst, line []byte) []byte {
	base := len(dst)
	dst = append(dst, bytes.TrimSpace(line)...)
	for i, b := range dst[base:] {
		if b >= 'a' && b <= 'z' {
			dst[base+i] = b - ('a' - 'A')
		}
	}
	return dst
}
