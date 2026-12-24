package engine

import "sort"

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

func scanNonACGTHalos(seq []byte, cp *CompiledPanel, tryStart func(pairIdx int, which byte, start int)) {
	if cp == nil || cp.Cfg.MaxMM <= 0 || tryStart == nil {
		return
	}

	runs := nonACGTRanges(seq)
	if len(runs) == 0 {
		return
	}

	byLen := make(map[int][]seqRange)
	scan := func(pairIdx int, which byte, primerLen int) {
		if !compiledHas(cp.Have, pairIdx, which) || primerLen > len(seq) {
			return
		}
		ranges, ok := byLen[primerLen]
		if !ok {
			ranges = matchableHaloRanges(primerLen, cp.Cfg.MaxMM, runs)
			byLen[primerLen] = ranges
		}
		for _, r := range ranges {
			lo, hi := r.start, r.end
			if lo < 0 {
				lo = 0
			}
			if limit := len(seq) - primerLen + 1; hi > limit {
				hi = limit
			}
			for start := lo; start < hi; start++ {
				tryStart(pairIdx, which, start)
			}
		}
	}
	for i := range cp.Pairs {
		scan(i, 'A', len(cp.fwdASeq(i)))
		scan(i, 'B', len(cp.fwdBSeq(i)))
		scan(i, 'a', len(cp.rcASeq(i)))
		scan(i, 'b', len(cp.rcBSeq(i)))
	}
}
