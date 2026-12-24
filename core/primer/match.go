// core/primer/match.go
package primer

import "bytes"

/* ----------------------- types --------------------- */

type Match struct {
	Pos         int
	Mismatches  int
	Length      int
	MismatchIdx []int // 0‑based positions in primer (5'→3') that mismatched
}

/* ---------------------- helpers -------------------- */

func isUnambiguous(p []byte) bool {
	for _, c := range p {
		if c != 'A' && c != 'C' && c != 'G' && c != 'T' {
			return false
		}
	}
	return true
}

/* --------------------------- FindMatches (cap) -------------------------- */

// capHits == 0  ➜ unlimited
// terminalWindow: N bases at the primer 3' end where mismatches are disallowed (0=allow)
func FindMatches(seq, primer []byte, maxMM, capHits, terminalWindow int) []Match {
	return FindMatchesWindows(seq, primer, maxMM, capHits, 0, terminalWindow)
}

// FindMatchesWindows is FindMatches with a protected window at each end of the
// pattern. Reverse-complement patterns carry the primer's 3' end on the left.
// Both windows apply before capHits, so rejected sites never use up the cap.
func FindMatchesWindows(seq, primer []byte, maxMM, capHits, leftWindow, rightWindow int) []Match {
	pl := len(primer)
	if pl == 0 || len(seq) < pl {
		return nil
	}

	// Exact‑match fast path: SIMD'd bytes.Index jump scanning.
	// Safe with any window because mismatches=0.
	if maxMM <= 0 && isUnambiguous(primer) {
		out := make([]Match, 0, 8)
		for i := 0; ; {
			j := bytes.Index(seq[i:], primer)
			if j < 0 {
				break
			}
			pos := i + j
			out = append(out, Match{Pos: pos, Mismatches: 0, Length: pl})
			if capHits > 0 && len(out) >= capHits {
				break
			}
			i = pos + 1
		}
		return out
	}

	out := make([]Match, 0, 8)
	rightCut := pl // first protected index at the right end
	if rightWindow > 0 {
		rightCut = pl - rightWindow
	}

window:
	for pos := 0; pos <= len(seq)-pl; pos++ {
		mm := 0
		for j := 0; j < pl; j++ {
			if !BaseMatch(seq[pos+j], primer[j]) {
				mm++
				if mm > maxMM || j < leftWindow || j >= rightCut {
					continue window
				}
			}
		}
		// Allocate mismatch indexes only for accepted sites.
		var idx []int
		if mm > 0 {
			idx = make([]int, 0, mm)
			for j := 0; j < pl; j++ {
				if !BaseMatch(seq[pos+j], primer[j]) {
					idx = append(idx, j)
				}
			}
		}
		out = append(out, Match{Pos: pos, Mismatches: mm, Length: pl, MismatchIdx: idx})
		if capHits > 0 && len(out) >= capHits {
			break // early stop to cap memory
		}
	}
	return out
}
