package engine

import "ipcr-core/primer"

// primerSite is one distinct sequence to search for on the forward strand.
// Pairs that share a primer, including --self pairs, share its sites.
type primerSite struct {
	pat         []byte
	mask        []byte // IUPAC mask of each pattern base
	left, right int    // protected bases at each end of pat

	seeded  bool
	seedOff int
	seedLen int
}

// Orientations of one primer pair, indexing CompiledPanel.siteOf.
const (
	siteFwdA = iota // forward primer
	siteFwdB        // reverse primer
	siteRevA        // rc(forward primer)
	siteRevB        // rc(reverse primer)
	sitesPerPair
)

// genomeMask is the IUPAC mask of upper-case A/C/G/T and zero, which never
// matches, for every other byte.
var genomeMask = func() [256]byte {
	var table [256]byte
	for _, b := range []byte("ACGT") {
		table[b] = primer.BaseMask(b)
	}
	return table
}()

func newPrimerSite(pat []byte, left, right int) primerSite {
	s := primerSite{pat: pat, mask: make([]byte, len(pat)), left: left, right: right}
	for i, b := range pat {
		s.mask[i] = primer.BaseMask(b)
	}
	return s
}

func (s *primerSite) protected(i int) bool {
	return i < s.left || i >= len(s.pat)-s.right
}

// verify compares the whole pattern with seq at start.
func (s *primerSite) verify(seq []byte, start, maxMM int) (primer.Match, bool) {
	if start < 0 || start+len(s.mask) > len(seq) {
		return primer.Match{}, false
	}
	window := seq[start : start+len(s.mask)]
	mm := 0
	for i, m := range s.mask {
		if genomeMask[window[i]]&m == 0 {
			mm++
			if mm > maxMM || s.protected(i) {
				return primer.Match{}, false
			}
		}
	}
	match := primer.Match{Pos: start, Mismatches: mm, Length: len(s.pat)}
	if mm > 0 { // allocate only for accepted sites
		match.MismatchIdx = make([]int, 0, mm)
		for i, m := range s.mask {
			if genomeMask[window[i]]&m == 0 {
				match.MismatchIdx = append(match.MismatchIdx, i)
			}
		}
	}
	return match, true
}
