package engine

import (
	"ipcr-core/primer"
	"sort"
)

// seqRange is a half-open interval [start, end) over sequence coordinates.
type seqRange struct {
	start int
	end   int
}

func nonACGTRanges(seq []byte) []seqRange {
	var ranges []seqRange
	for i := 0; i < len(seq); {
		if baseCode[seq[i]] >= 0 {
			i++
			continue
		}

		start := i
		for i < len(seq) && baseCode[seq[i]] < 0 {
			i++
		}
		ranges = append(ranges, seqRange{start: start, end: i})
	}
	return ranges
}

// matchableHaloRanges returns the start ranges, ascending and disjoint, whose
// primerLen window covers 1..maxMM bytes of some non-ACGT run. A non-ACGT byte is
// always a mismatch, so windows deeper inside a run can never match. Skipping
// them keeps assembly gaps of millions of N from being verified base by base.
func matchableHaloRanges(primerLen, maxMM int, runs []seqRange) []seqRange {
	starts := make([]seqRange, 0, 2*len(runs))
	for _, r := range runs {
		first, last := r.start-primerLen+1, r.end-1
		if r.end-r.start <= maxMM || primerLen <= maxMM {
			starts = append(starts, seqRange{first, last + 1})
			continue
		}
		starts = append(starts, seqRange{first, first + maxMM}, seqRange{last - maxMM + 1, last + 1})
	}
	sort.Slice(starts, func(i, j int) bool { return starts[i].start < starts[j].start })
	merged := starts[:0]
	for _, s := range starts {
		if n := len(merged); n > 0 && s.start <= merged[n-1].end {
			if s.end > merged[n-1].end {
				merged[n-1].end = s.end
			}
			continue
		}
		merged = append(merged, s)
	}
	return merged
}

// scanNonACGT adds the matches of seeded sites whose seed span overlaps a
// non-ACGT byte. The seed scan and this pass cover disjoint starts, both in
// ascending order, so keeping the leftmost HitCap of their union gives the same
// result as a capped full scan.
func (cp *CompiledPanel) scanNonACGT(seq []byte, n int, matches [][]primer.Match) {
	runs := nonACGTRanges(seq)
	if len(runs) == 0 {
		return
	}
	hitCap := cp.Cfg.HitCap
	byLen := make(map[int][]seqRange)
	for i := range cp.sites {
		s := &cp.sites[i]
		if !s.seeded {
			continue
		}
		ranges, ok := byLen[len(s.pat)]
		if !ok {
			ranges = matchableHaloRanges(len(s.pat), cp.Cfg.MaxMM, runs)
			byLen[len(s.pat)] = ranges
		}
		seeded := len(matches[i])
	ranges:
		for _, r := range ranges {
			for start := max(r.start, 0); start < min(r.end, n); start++ {
				m, ok := s.verify(seq, start, cp.Cfg.MaxMM)
				if !ok || isACGT(seq[start+s.seedOff:start+s.seedOff+s.seedLen]) {
					continue
				}
				matches[i] = append(matches[i], m)
				if hitCap > 0 && len(matches[i])-seeded >= hitCap {
					break ranges
				}
			}
		}
		if len(matches[i]) > seeded {
			matches[i] = sortMatchesByPos(matches[i])
			if hitCap > 0 && len(matches[i]) > hitCap {
				matches[i] = matches[i][:hitCap]
			}
		}
	}
}

func isACGT(seq []byte) bool {
	for _, b := range seq {
		if baseCode[b] < 0 {
			return false
		}
	}
	return true
}
