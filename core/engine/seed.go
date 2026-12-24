// core/engine/seed.go
package engine

import (
	"ipcr-core/primer"
	"math/bits"
)

// Seeds only nominate candidate positions; every candidate is verified against
// the full primer. A seed is a window of the primer expanded to every A/C/G/T
// word that a site allowed by the mismatch model could contain there.

const (
	// maxSeedLen bounds seeds so that a seedTable bitmap (4^12 bits, 2 MiB) stays
	// within the CPU cache. Longer configured seeds are shortened, which cannot
	// change results because seeds are only a filter.
	maxSeedLen = 12

	// ApproxSeedMaxVariantsPerOrientation bounds seed expansion for one primer
	// orientation. Orientations that exceed it are scanned directly instead,
	// without disabling seeding for the rest of the panel.
	ApproxSeedMaxVariantsPerOrientation = 50000
)

// baseCode maps A/C/G/T to 2-bit codes. Other bytes map to -1 and interrupt
// seed words.
var baseCode = func() [256]int8 {
	var table [256]int8
	for i := range table {
		table[i] = -1
	}
	for code, b := range []byte("ACGT") {
		table[b] = int8(code)
		table[b|0x20] = int8(code)
	}
	return table
}()

// seedWord says that a site's primer can contain this encoded seed word.
type seedWord struct {
	code uint32
	site uint32
}

// seedTable maps encoded words of one length to primer sites. A bitmap rejects
// most words with a single load, whatever the panel size. The rank index then
// turns a set bit into its position in the starts table.
type seedTable struct {
	k      int
	bits   []uint64
	rank   []uint32 // set bits before each bitmap word
	starts []uint32 // per distinct word, offset into sites; one extra at the end
	sites  []uint32
}

func newSeedTable(k int, words []seedWord) *seedTable {
	t := &seedTable{k: k, bits: make([]uint64, (1<<(2*k)+63)/64)}
	for _, w := range words {
		t.bits[w.code>>6] |= 1 << (w.code & 63)
	}
	t.rank = make([]uint32, len(t.bits))
	distinct := uint32(0)
	for i, b := range t.bits {
		t.rank[i] = distinct
		distinct += uint32(bits.OnesCount64(b))
	}

	// Counting sort by word, keeping sites in insertion order.
	t.starts = make([]uint32, distinct+1)
	for _, w := range words {
		t.starts[t.index(w.code)+1]++
	}
	for i := 1; i < len(t.starts); i++ {
		t.starts[i] += t.starts[i-1]
	}
	next := append([]uint32(nil), t.starts...)
	t.sites = make([]uint32, len(words))
	for _, w := range words {
		i := t.index(w.code)
		t.sites[next[i]] = w.site
		next[i]++
	}
	return t
}

// index returns the starts index of a word whose bit is set.
func (t *seedTable) index(code uint32) uint32 {
	below := t.bits[code>>6] & (1<<(code&63) - 1)
	return t.rank[code>>6] + uint32(bits.OnesCount64(below))
}

// scan calls hit with the start of every seed word in seq that some primer site
// can contain, in ascending order.
func (t *seedTable) scan(seq []byte, hit func(start int, sites []uint32)) {
	mask := uint32(1)<<(2*t.k) - 1
	code := uint32(0)
	need := t.k // bases still missing from the current word
	for i, b := range seq {
		c := baseCode[b]
		if c < 0 {
			need = t.k
			continue
		}
		code = (code<<2 | uint32(c)) & mask
		if need > 1 {
			need--
			continue
		}
		if t.bits[code>>6]>>(code&63)&1 == 0 {
			continue
		}
		j := t.index(code)
		hit(i-t.k+1, t.sites[t.starts[j]:t.starts[j+1]])
	}
}

// effectiveSeedLen returns the seed length for one primer. cfg == 0 means auto.
func effectiveSeedLen(primerLen, cfg int) int {
	k := maxSeedLen
	if cfg > 0 && cfg < k {
		k = cfg
	}
	if primerLen < k {
		k = primerLen
	}
	return k
}

// chooseSeedSpan returns the k-base window with the fewest variants. Ties go to
// the end that holds the primer's 3' terminal window.
func chooseSeedSpan(pat []byte, k int, preferRight bool) int {
	best, bestScore := 0, uint64(0)
	for off := 0; off+k <= len(pat); off++ {
		score := uint64(1)
		for _, p := range pat[off : off+k] {
			score *= uint64(bits.OnesCount8(primer.BaseMask(p)))
		}
		if off == 0 || score < bestScore || (score == bestScore && preferRight) {
			best, bestScore = off, score
		}
	}
	return best
}

// enumerateSeedWords appends every encoded word that s can contain at its seed
// span. It reports false, leaving words unchanged, if there are none or more than
// limit.
func enumerateSeedWords(words []seedWord, s *primerSite, id uint32, maxMM, limit int) ([]seedWord, bool) {
	base := len(words)
	ok := true
	var walk func(pos, mm int, code uint32)
	walk = func(pos, mm int, code uint32) {
		if !ok {
			return
		}
		if pos == s.seedOff+s.seedLen {
			if len(words)-base >= limit {
				ok = false
				return
			}
			words = append(words, seedWord{code: code, site: id})
			return
		}
		allowed := s.mask[pos]
		for c := uint32(0); c < 4; c++ {
			next := mm
			if allowed>>c&1 == 0 {
				next++
				if next > maxMM || s.protected(pos) {
					continue
				}
			}
			walk(pos+1, next, code<<2|c)
		}
	}
	walk(s.seedOff, 0, 0)
	if !ok || len(words) == base {
		return words[:base], false
	}
	return words, true
}
