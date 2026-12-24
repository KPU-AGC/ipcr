// core/engine/engine.go
package engine

import (
	"ipcr-core/primer"
	"sort"
	"sync/atomic"
)

// Config holds PCR simulation parameters.
type Config struct {
	MaxMM          int
	TerminalWindow int // N bases at primer 3' end where mismatches are disallowed (0=allow)
	MinLen         int
	MaxLen         int
	HitCap         int
	NeedSites      bool // only compute FwdSite/RevSite for pretty text
	SeedLen        int  // seed length for multi-pattern scan (0=auto/full-length as implemented in seed.go)
	Circular       bool // treat templates as circular if true
}

// Engine runs PCR simulations with given config.
type Engine struct {
	cfg           Config
	hitCapReached atomic.Bool
}

// HitCapReached reports whether any scan so far stored HitCap matches for a
// primer orientation, which means later matches may have been dropped.
func (e *Engine) HitCapReached() bool { return e.hitCapReached.Load() }

// New creates a new Engine.
func New(c Config) *Engine { return &Engine{cfg: c} }

// SetHitCap updates the hit cap after creation.
func (e *Engine) SetHitCap(n int) { e.cfg.HitCap = n }

// -------------------- Existing single-pair path (now delegates) ------------
func (e *Engine) Simulate(seqID string, seq []byte, p primer.Pair) []Product {
	// Single source of truth: reuse the seeded batch path for one pair.
	return e.SimulateBatch(seqID, seq, []primer.Pair{p})
}

// -------------------- Seeded batch path (all pairs per chunk) --------------

type perPair struct {
	fwdA []primer.Match
	fwdB []primer.Match
	revA []primer.Match // rc(A) verified on forward genome
	revB []primer.Match // rc(B) verified on forward genome
}

// SimulateBatch scans seeds for all pairs in one pass, verifies candidates,
// then joins per pair to produce Products.
func (e *Engine) SimulateBatch(seqID string, seq []byte, pairs []primer.Pair) []Product {
	return e.SimulateCompiled(seqID, seq, e.CompilePanel(pairs))
}

func sortMatchesByPos(ms []primer.Match) []primer.Match {
	if matchesSortedByPos(ms) {
		return ms
	}
	sort.SliceStable(ms, func(i, j int) bool { return ms[i].Pos < ms[j].Pos })
	return ms
}

func matchesSortedByPos(ms []primer.Match) bool {
	for i := 1; i < len(ms); i++ {
		if ms[i].Pos < ms[i-1].Pos {
			return false
		}
	}
	return true
}

func lowerBoundMatchPos(ms []primer.Match, pos int) int {
	return sort.Search(len(ms), func(i int) bool { return ms[i].Pos >= pos })
}

func upperBoundMatchPos(ms []primer.Match, pos int) int {
	return sort.Search(len(ms), func(i int) bool { return ms[i].Pos > pos })
}

// -------------------------- Join & helpers ----------------------------------

func (e *Engine) joinProducts(seqID string, seq []byte, p primer.Pair,
	fwdA, fwdB, revA, revB []primer.Match,
) []Product {
	var out []Product
	_ = e.forEachJoinedProduct(seqID, seq, p, fwdA, fwdB, revA, revB, func(product Product) error {
		out = append(out, product)
		return nil
	})
	return out
}

func (e *Engine) forEachJoinedProduct(seqID string, seq []byte, p primer.Pair,
	fwdA, fwdB, revA, revB []primer.Match,
	emit func(Product) error,
) error {
	if emit == nil {
		return nil
	}
	// Resolve product-length bounds (pair overrides engine cfg; 0 = unbounded)
	minL := p.MinProduct
	maxL := p.MaxProduct
	if minL == 0 {
		minL = e.cfg.MinLen
	}
	if maxL == 0 {
		maxL = e.cfg.MaxLen
	}

	// A (fwd) × rc(B) => "forward"
	if err := e.joinStrand(seqID, seq, p.ID, "forward", minL, maxL, p.Forward, p.Reverse, fwdA, revB, emit); err != nil {
		return err
	}
	// A self pair has the same sites in both roles, so one orientation covers it.
	if p.Forward == p.Reverse {
		return nil
	}
	// B (fwd) × rc(A) => "revcomp"
	return e.joinStrand(seqID, seq, p.ID, "revcomp", minL, maxL, p.Reverse, p.Forward, fwdB, revA, emit)
}

// joinStrand pairs each left-primer site with every right-primer site that lies
// downstream within the length bounds, farthest first.
//
// On circular templates "downstream" continues past the origin and a site may
// span it. Coordinates stay within [0, len(seq)], so Start > End marks most
// wrapped products. Length is always the true product length, which exceeds the
// template length when the two sites overlap around the circle.
func (e *Engine) joinStrand(seqID string, seq []byte, id, typ string, minL, maxL int,
	leftPrimer, rightPrimer string, left, right []primer.Match, emit func(Product) error,
) error {
	n := len(seq)
	llen, rlen := len(leftPrimer), len(rightPrimer)
	right = sortMatchesByPos(right)

	for _, ml := range left {
		// join emits right sites in [lo, hi], where offset is added to a right
		// site's position to unroll the circle.
		join := func(lo, hi, offset int) error {
			if minL > 0 {
				if v := ml.Pos + minL - rlen - offset; v > lo {
					lo = v
				}
			}
			if maxL > 0 {
				if v := ml.Pos + maxL - rlen - offset; v < hi {
					hi = v
				}
			}
			if lo > hi {
				return nil
			}
			first := lowerBoundMatchPos(right, lo)
			for j := upperBoundMatchPos(right, hi) - 1; j >= first; j-- {
				mr := right[j]
				end := mr.Pos + rlen
				if end > n {
					end -= n
				}
				var leftSite, rightSite string
				if e.cfg.NeedSites {
					leftSite = string(templateSlice(seq, ml.Pos, llen))
					rightSite = string(primer.RevComp(templateSlice(seq, mr.Pos, rlen)))
				}
				if err := emit(Product{
					ExperimentID:   id,
					SequenceID:     seqID,
					Start:          ml.Pos,
					End:            end,
					Length:         mr.Pos + offset + rlen - ml.Pos,
					Type:           typ,
					FwdMM:          ml.Mismatches,
					RevMM:          mr.Mismatches,
					FwdMismatchIdx: ml.MismatchIdx,
					RevMismatchIdx: flipIdx(rlen, mr.MismatchIdx),
					FwdPrimer:      leftPrimer,
					RevPrimer:      rightPrimer,
					FwdSite:        leftSite,
					RevSite:        rightSite,
				}); err != nil {
					return err
				}
			}
			return nil
		}

		if !e.cfg.Circular {
			if err := join(ml.Pos+1, n-rlen, 0); err != nil {
				return err
			}
			continue
		}
		if err := join(ml.Pos+1, n-1, 0); err != nil {
			return err
		}
		if err := join(0, ml.Pos-1, n); err != nil {
			return err
		}
	}
	return nil
}

func flipIdx(n int, idx []int) []int {
	if len(idx) == 0 {
		return nil
	}
	out := make([]int, len(idx))
	for i, v := range idx {
		out[i] = n - 1 - v
	}
	return out
}

// templateSlice returns length bases from start, wrapping past the origin.
func templateSlice(seq []byte, start, length int) []byte {
	if start+length <= len(seq) {
		return seq[start : start+length]
	}
	out := make([]byte, 0, length)
	for len(out) < length {
		take := len(seq) - start
		if take > length-len(out) {
			take = length - len(out)
		}
		out = append(out, seq[start:start+take]...)
		start = 0
	}
	return out
}

// ProductSequence returns the amplicon, including products that wrap past the
// origin of a circular template.
func ProductSequence(seq []byte, p Product) string {
	length := p.Length
	if length <= 0 {
		length = p.End - p.Start
	}
	return string(templateSlice(seq, p.Start, length))
}

// scanTemplate returns the bytes to search for primer sites. Circular templates
// are extended past the origin so that sites spanning it are contiguous.
func (e *Engine) scanTemplate(seq []byte, maxPrimerLen int) []byte {
	extra := maxPrimerLen - 1
	if !e.cfg.Circular || extra <= 0 {
		return seq
	}
	if extra > len(seq) {
		extra = len(seq)
	}
	out := make([]byte, 0, len(seq)+extra)
	return append(append(out, seq...), seq[:extra]...)
}

// fullScan finds pat by direct comparison. scan must come from scanTemplate and
// n is the template length before extension.
func (e *Engine) fullScan(scan []byte, n int, pat []byte, leftWindow, rightWindow int) []primer.Match {
	if len(pat) > n {
		return nil
	}
	if e.cfg.Circular {
		scan = scan[:n+len(pat)-1] // each start in [0, n) exactly once
	}
	return primer.FindMatchesWindows(scan, pat, e.cfg.MaxMM, e.cfg.HitCap, leftWindow, rightWindow)
}

func maxPrimerLen(pairs []primer.Pair) int {
	longest := 0
	for _, p := range pairs {
		if len(p.Forward) > longest {
			longest = len(p.Forward)
		}
		if len(p.Reverse) > longest {
			longest = len(p.Reverse)
		}
	}
	return longest
}
