package thermo

import (
	"errors"
	"math"
	"strings"
)

const (
	StructureHairpin    = "hairpin"
	StructureSelfDimer  = "self-dimer"
	StructureCrossDimer = "cross-dimer"

	StructureModelContiguousStemV1 = "nn-contiguous-stem-v1"
	StructureModelStemLoopV2       = "nn-stem-loop-v2"
	StructureModelPartitionV1      = "nn-structure-partition-v1"
)

// StructureOptions configures the v1 secondary-structure evaluator.
type StructureOptions struct {
	Conditions Conditions
	MinStem    int
	MinLoop    int

	// V2 permits one interruption inside an otherwise Watson-Crick stem. Bulges
	// are one-sided interruptions; internal loops have unpaired bases on both
	// strands. The defaults keep the search conservative for primer-scale oligos.
	MaxBulge        int
	MaxInternalLoop int

	// PartitionMaxCandidates bounds the candidate ensemble used by the partition
	// evaluator. Zero uses a conservative primer-scale default.
	PartitionMaxCandidates int
}

// StructureResult describes the strongest contiguous nearest-neighbor structure
// found for a primer or primer pair. Coordinates are 0-based in the submitted
// 5'→3' sequence(s).
type StructureResult struct {
	Kind                 string
	Model                string
	DeltaGAtAnnealKcal   float64
	TmC                  float64
	AnnealMarginC        float64
	StemLen              int
	LoopLen              int
	AStart               int
	AEnd                 int
	BStart               int
	BEnd                 int
	ThreePrimeAnchored   bool
	BothThreePrimeAnchor bool

	SegmentCount            int
	BulgeCount              int
	InternalLoopCount       int
	DanglingEndCount        int
	LoopPenaltyKcal         float64
	BulgePenaltyKcal        float64
	InternalLoopPenaltyKcal float64
	DanglingAdjustmentKcal  float64

	// Ensemble fields are populated by StructureModelPartitionV1. The coordinate
	// fields continue to describe the best MFE candidate; these fields describe
	// the bounded Boltzmann ensemble around that candidate.
	EnsembleDeltaGAtAnnealKcal float64
	PartitionFunction          float64
	EnsembleWeight             float64
	EnsembleCandidateCount     int

	// DP fields are populated by the non-crossing hairpin dynamic-programming
	// partition layer. They are separate from candidate enumeration metadata.
	DPCellCount                  int
	DPStateCount                 int
	DPExpectedPairs              float64
	DPMFEDeltaGAtAnnealKcal      float64
	DPEnsembleDeltaGAtAnnealKcal float64
}

func DefaultStructureOptions(cond Conditions) StructureOptions {
	return StructureOptions{
		Conditions:             cond.WithDefaults(),
		MinStem:                4,
		MinLoop:                3,
		MaxBulge:               2,
		MaxInternalLoop:        2,
		PartitionMaxCandidates: 256,
	}
}

func BestHairpin(seq5to3 string, opts StructureOptions) (StructureResult, bool, error) {
	opts = normalizeStructureOptions(opts)
	seq, ok := normalizeACGTStructure(seq5to3)
	if !ok {
		return StructureResult{}, false, errors.New("hairpin: sequence must be A/C/G/T")
	}
	if len(seq) < 2*opts.MinStem+opts.MinLoop {
		return StructureResult{}, false, nil
	}

	var best StructureResult
	for i := 0; i <= len(seq)-opts.MinStem-opts.MinLoop-opts.MinStem; i++ {
		for j := i + opts.MinStem + opts.MinLoop; j <= len(seq)-opts.MinStem; j++ {
			maxStem := len(seq) - j
			if byLoop := j - i - opts.MinLoop; byLoop < maxStem {
				maxStem = byLoop
			}
			for stem := opts.MinStem; stem <= maxStem; stem++ {
				if !hairpinStemWC(seq, i, j, stem) {
					continue
				}
				loopLen := j - (i + stem)
				top := seq[i : i+stem]
				target3 := reverseStructure(seq[j : j+stem])
				cand, err := stemThermo(StructureHairpin, top, target3, opts.Conditions, loopLen)
				if err != nil {
					continue
				}
				cand.AStart, cand.AEnd = i, i+stem
				cand.BStart, cand.BEnd = j, j+stem
				cand.ThreePrimeAnchored = cand.AEnd == len(seq) || cand.BEnd == len(seq)
				cand.BothThreePrimeAnchor = false
				if betterStructureResult(cand, best) {
					best = cand
				}
			}
		}
	}
	return best, best.StemLen > 0, nil
}

func BestSelfDimer(seq5to3 string, opts StructureOptions) (StructureResult, bool, error) {
	return bestDimer(seq5to3, seq5to3, opts, StructureSelfDimer)
}

func BestCrossDimer(a5to3, b5to3 string, opts StructureOptions) (StructureResult, bool, error) {
	return bestDimer(a5to3, b5to3, opts, StructureCrossDimer)
}

func BestHairpinV2(seq5to3 string, opts StructureOptions) (StructureResult, bool, error) {
	v1, ok1, err := BestHairpin(seq5to3, opts)
	if err != nil {
		return StructureResult{}, false, err
	}
	if ok1 {
		v1.Model = StructureModelContiguousStemV1
	}
	v2, ok2, err := bestHairpinGapped(seq5to3, opts)
	if err != nil {
		return v1, ok1, err
	}
	if ok2 && betterStructureResult(v2, v1) {
		return v2, true, nil
	}
	return v1, ok1, nil
}

func BestSelfDimerV2(seq5to3 string, opts StructureOptions) (StructureResult, bool, error) {
	return bestDimerV2(seq5to3, seq5to3, opts, StructureSelfDimer)
}

func BestCrossDimerV2(a5to3, b5to3 string, opts StructureOptions) (StructureResult, bool, error) {
	return bestDimerV2(a5to3, b5to3, opts, StructureCrossDimer)
}

func BestHairpinPartition(seq5to3 string, opts StructureOptions) (StructureResult, bool, error) {
	opts = normalizeStructureOptions(opts)
	seq, ok := normalizeACGTStructure(seq5to3)
	if !ok {
		return StructureResult{}, false, errors.New("hairpin: sequence must be A/C/G/T")
	}
	candidates, err := hairpinPartitionCandidates(seq, opts)
	if err != nil {
		return StructureResult{}, false, err
	}
	best, ok, err := partitionStructureEnsemble(candidates, opts.Conditions)
	if err != nil || !ok {
		return best, ok, err
	}
	mergeHairpinDPEnsemble(&best, hairpinDPPartition(seq, opts))
	return best, true, nil
}

func BestSelfDimerPartition(seq5to3 string, opts StructureOptions) (StructureResult, bool, error) {
	return bestDimerPartition(seq5to3, seq5to3, opts, StructureSelfDimer)
}

func BestCrossDimerPartition(a5to3, b5to3 string, opts StructureOptions) (StructureResult, bool, error) {
	return bestDimerPartition(a5to3, b5to3, opts, StructureCrossDimer)
}

func bestDimer(a5to3, b5to3 string, opts StructureOptions, kind string) (StructureResult, bool, error) {
	opts = normalizeStructureOptions(opts)
	a, okA := normalizeACGTStructure(a5to3)
	b, okB := normalizeACGTStructure(b5to3)
	if !okA || !okB {
		return StructureResult{}, false, errors.New("dimer: sequences must be A/C/G/T")
	}
	if len(a) < opts.MinStem || len(b) < opts.MinStem {
		return StructureResult{}, false, nil
	}

	bTarget3 := reverseStructure(b)
	var best StructureResult
	for i := 0; i <= len(a)-opts.MinStem; i++ {
		for j := 0; j <= len(bTarget3)-opts.MinStem; j++ {
			run := 0
			for i+run < len(a) && j+run < len(bTarget3) && wc(a[i+run], bTarget3[j+run]) {
				run++
			}
			if run < opts.MinStem {
				continue
			}
			cand, err := stemThermo(kind, a[i:i+run], bTarget3[j:j+run], opts.Conditions, 0)
			if err != nil {
				continue
			}
			cand.AStart, cand.AEnd = i, i+run
			cand.BStart, cand.BEnd = len(b)-(j+run), len(b)-j
			a3 := cand.AEnd == len(a)
			b3 := cand.BEnd == len(b)
			cand.ThreePrimeAnchored = a3 || b3
			cand.BothThreePrimeAnchor = a3 && b3
			if betterStructureResult(cand, best) {
				best = cand
			}
		}
	}
	return best, best.StemLen > 0, nil
}

func stemThermo(kind, top5to3, target3to5 string, cond Conditions, loopLen int) (StructureResult, error) {
	if len(top5to3) != len(target3to5) || len(top5to3) == 0 {
		return StructureResult{}, errors.New("structure stem: invalid stem")
	}
	cond = cond.WithDefaults()
	local := cond
	local.SelfComplementary = kind == StructureSelfDimer
	res, err := Tm(top5to3, target3to5, local.TmInput())
	if err != nil {
		return StructureResult{}, err
	}
	in := local.TmInput()
	denom := res.DS_Na + Rcal*math.Log(in.CT/float64(in.X))
	if kind == StructureHairpin {
		denom = res.DS_Na
	}
	dh := res.DH_kcal
	loopPenalty := 0.0
	if kind == StructureHairpin {
		// Tm() describes two separate strands, so its sums include bimolecular
		// initiation and, for palindromic stems, the symmetry correction. Neither
		// applies to a unimolecular hairpin: the loop term is its initiation cost.
		dh -= initDH
		denom -= initDS
		if isSelfCompl(top5to3) {
			dh -= symmDH
			denom -= symmDS
		}
		// Loop closure is entropic (ΔH° = 0), so the tabulated ΔG°37 is carried
		// as an entropy and scales with temperature.
		loopPenalty = hairpinLoopPenaltyKcal(loopLen)
		denom -= loopPenalty * 1000.0 / 310.15
	}
	dg := dh - (cond.AnnealC+273.15)*denom/1000.0
	tmC := res.TmC
	if kind == StructureHairpin && denom != 0 {
		tmC = dh*1000.0/denom - 273.15
	}
	return StructureResult{
		Kind:               kind,
		Model:              StructureModelContiguousStemV1,
		DeltaGAtAnnealKcal: dg,
		TmC:                tmC,
		AnnealMarginC:      tmC - cond.AnnealC,
		StemLen:            len(top5to3),
		LoopLen:            loopLen,
		SegmentCount:       1,
		LoopPenaltyKcal:    loopPenalty,
	}, nil
}

type gappedStemCandidate struct {
	aStart int
	bStart int
	stem1  int
	gapA   int
	gapB   int
	stem2  int
}

func (c gappedStemCandidate) aEnd() int    { return c.aStart + c.stem1 + c.gapA + c.stem2 }
func (c gappedStemCandidate) bEnd() int    { return c.bStart + c.stem1 + c.gapB + c.stem2 }
func (c gappedStemCandidate) stemLen() int { return c.stem1 + c.stem2 }

func bestHairpinGapped(seq5to3 string, opts StructureOptions) (StructureResult, bool, error) {
	opts = normalizeStructureOptions(opts)
	seq, ok := normalizeACGTStructure(seq5to3)
	if !ok {
		return StructureResult{}, false, errors.New("hairpin: sequence must be A/C/G/T")
	}
	if len(seq) < 2*opts.MinStem+opts.MinLoop+1 {
		return StructureResult{}, false, nil
	}

	var best StructureResult
	for i := 0; i < len(seq); i++ {
		for j := i + opts.MinStem + opts.MinLoop; j < len(seq); j++ {
			rightArm := seq[j:]
			target3 := reverseStructure(rightArm)
			for _, cand := range enumerateGappedStemCandidates(seq, target3, i, 0, opts) {
				loopLen := j - cand.aEnd()
				if loopLen < opts.MinLoop || cand.bEnd() > len(target3) {
					continue
				}
				res, err := gappedStemThermo(StructureHairpin, seq, target3, cand, opts.Conditions, loopLen)
				if err != nil {
					continue
				}
				res.AStart, res.AEnd = cand.aStart, cand.aEnd()
				// target3 is reverse(rightArm); convert back to original sequence coordinates.
				res.BStart, res.BEnd = j+len(rightArm)-cand.bEnd(), j+len(rightArm)-cand.bStart
				res.ThreePrimeAnchored = res.AEnd == len(seq) || res.BEnd == len(seq)
				if betterStructureResult(res, best) {
					best = res
				}
			}
		}
	}
	return best, best.StemLen > 0, nil
}

func bestDimerV2(a5to3, b5to3 string, opts StructureOptions, kind string) (StructureResult, bool, error) {
	v1, ok1, err := bestDimer(a5to3, b5to3, opts, kind)
	if err != nil {
		return StructureResult{}, false, err
	}
	if ok1 {
		v1.Model = StructureModelContiguousStemV1
	}
	opts = normalizeStructureOptions(opts)
	a, okA := normalizeACGTStructure(a5to3)
	b, okB := normalizeACGTStructure(b5to3)
	if !okA || !okB {
		return StructureResult{}, false, errors.New("dimer: sequences must be A/C/G/T")
	}
	bTarget3 := reverseStructure(b)

	best := v1
	for i := 0; i < len(a); i++ {
		for j := 0; j < len(bTarget3); j++ {
			for _, cand := range enumerateGappedStemCandidates(a, bTarget3, i, j, opts) {
				if cand.aEnd() > len(a) || cand.bEnd() > len(bTarget3) {
					continue
				}
				res, err := gappedStemThermo(kind, a, bTarget3, cand, opts.Conditions, 0)
				if err != nil {
					continue
				}
				res.AStart, res.AEnd = cand.aStart, cand.aEnd()
				res.BStart, res.BEnd = len(b)-cand.bEnd(), len(b)-cand.bStart
				a3 := res.AEnd == len(a)
				b3 := res.BEnd == len(b)
				res.ThreePrimeAnchored = a3 || b3
				res.BothThreePrimeAnchor = a3 && b3
				if betterStructureResult(res, best) {
					best = res
				}
			}
		}
	}
	return best, best.StemLen > 0, nil
}

func enumerateGappedStemCandidates(top, target3 string, aStart, bStart int, opts StructureOptions) []gappedStemCandidate {
	minSeg := 2
	if opts.MinStem < 4 {
		minSeg = 1
	}
	out := make([]gappedStemCandidate, 0)
	maxA := len(top) - aStart
	maxB := len(target3) - bStart
	for stem1 := minSeg; stem1 <= maxA && stem1 <= maxB; stem1++ {
		if !segmentWC(top, target3, aStart, bStart, stem1) {
			break
		}
		for gapA := 0; gapA <= opts.MaxBulge; gapA++ {
			for gapB := 0; gapB <= opts.MaxInternalLoop; gapB++ {
				if gapA == 0 && gapB == 0 {
					continue
				}
				if gapA > 0 && gapB > 0 && (gapA > opts.MaxInternalLoop || gapB > opts.MaxInternalLoop) {
					continue
				}
				a2 := aStart + stem1 + gapA
				b2 := bStart + stem1 + gapB
				if a2 >= len(top) || b2 >= len(target3) {
					continue
				}
				for stem2 := minSeg; a2+stem2 <= len(top) && b2+stem2 <= len(target3); stem2++ {
					if !segmentWC(top, target3, a2, b2, stem2) {
						break
					}
					if stem1+stem2 < opts.MinStem {
						continue
					}
					out = append(out, gappedStemCandidate{aStart: aStart, bStart: bStart, stem1: stem1, gapA: gapA, gapB: gapB, stem2: stem2})
				}
			}
		}
	}
	return out
}

func segmentWC(top, target3 string, aStart, bStart, n int) bool {
	if aStart < 0 || bStart < 0 || aStart+n > len(top) || bStart+n > len(target3) {
		return false
	}
	for k := 0; k < n; k++ {
		if !wc(top[aStart+k], target3[bStart+k]) {
			return false
		}
	}
	return true
}

func gappedStemThermo(kind, top, target3 string, cand gappedStemCandidate, cond Conditions, loopLen int) (StructureResult, error) {
	seg1Top := top[cand.aStart : cand.aStart+cand.stem1]
	seg1Target := target3[cand.bStart : cand.bStart+cand.stem1]
	seg2TopStart := cand.aStart + cand.stem1 + cand.gapA
	seg2TargetStart := cand.bStart + cand.stem1 + cand.gapB
	seg2Top := top[seg2TopStart : seg2TopStart+cand.stem2]
	seg2Target := target3[seg2TargetStart : seg2TargetStart+cand.stem2]

	joinedTop := seg1Top + seg2Top
	joinedTarget := seg1Target + seg2Target
	res, err := stemThermo(kind, joinedTop, joinedTarget, cond, loopLen)
	if err != nil {
		return StructureResult{}, err
	}
	res.Model = StructureModelStemLoopV2
	res.StemLen = cand.stemLen()
	res.SegmentCount = 2
	res.LoopLen = loopLen

	gapPenalty := structureGapPenaltyKcal(top, target3, cand, cond)
	danglingAdjustment := structureDanglingAdjustmentKcal(top, target3, cand)
	if cand.gapA > 0 && cand.gapB > 0 {
		res.InternalLoopCount = 1
		res.InternalLoopPenaltyKcal = gapPenalty
	} else {
		res.BulgeCount = 1
		res.BulgePenaltyKcal = gapPenalty
	}
	res.DanglingAdjustmentKcal = danglingAdjustment
	if danglingAdjustment != 0 {
		res.DanglingEndCount = 1
	}
	res.LoopPenaltyKcal += gapPenalty
	res.DeltaGAtAnnealKcal += gapPenalty + danglingAdjustment
	denom := structureDenomCalPerK(cond)
	res.TmC -= (gapPenalty + danglingAdjustment) * 1000.0 / denom
	res.AnnealMarginC = res.TmC - cond.WithDefaults().AnnealC
	return res, nil
}

// structureGapPenaltyKcal returns the free-energy cost of interrupting a stem,
// relative to the uninterrupted stem that gappedStemThermo scores first. That
// stem includes the stack across the gap. Only a single-base bulge keeps this
// stack, so every other interruption also gives it back.
func structureGapPenaltyKcal(top, target3 string, cand gappedStemCandidate, cond Conditions) float64 {
	gapA, gapB := cand.gapA, cand.gapB
	total := gapA + gapB
	if total <= 0 {
		return 0
	}
	if total == 1 {
		return loopInitiationKcal(bulgeLoopInitiation, 1)
	}
	a1 := cand.aStart + cand.stem1 - 1
	b1 := cand.bStart + cand.stem1 - 1
	a2, b2 := a1+gapA+1, b1+gapB+1
	lostStack := 0.0
	if prm, ok := stackParams(top[a1], top[a2]); ok {
		// Same temperature and entropy salt correction as the stem it came from.
		cond = cond.WithDefaults()
		salt := cond.SaltModel
		if salt == SaltModelOwczarzy08 {
			salt = SaltModelOwczarzyLite // needs one Na+-equivalent value for a single stack
		}
		ds := prm.DS + 0.368*math.Log(positiveSalt(EffectiveMonovalent(cond.NaM, cond.MgM, cond.DntpM, salt)))
		lostStack = -(prm.DH - (cond.AnnealC+273.15)*ds/1000.0)
	}
	if gapA == 0 || gapB == 0 {
		return loopInitiationKcal(bulgeLoopInitiation, total) + lostStack
	}
	if gapA == 1 && gapB == 1 {
		// A 1x1 internal loop is a single mismatch with its own measured terms.
		key := MismatchKey{P5: top[a1], P: top[a1+1], P3: top[a2], T5: target3[b1], T: target3[b1+1], T3: target3[b2]}
		if param, ok := curatedMismatchTripletsByKey[key]; ok {
			return param.DeltaG37kcal + lostStack
		}
	}
	asymmetry := math.Abs(float64(gapA - gapB))
	return loopInitiationKcal(internalLoopInitiation, total) + 0.3*asymmetry + lostStack
}

func structureDanglingAdjustmentKcal(top, target3 string, cand gappedStemCandidate) float64 {
	adj := 0.0
	for _, b := range unpairedStructureBases(top, cand.aStart+cand.stem1, cand.gapA) {
		adj += danglingBaseAdjustmentKcal(b)
	}
	for _, b := range unpairedStructureBases(target3, cand.bStart+cand.stem1, cand.gapB) {
		adj += danglingBaseAdjustmentKcal(b)
	}
	// Bound the v2 dangling-end approximation so it cannot dominate the loop cost.
	if adj < -0.30 {
		return -0.30
	}
	return adj
}

func unpairedStructureBases(s string, start, n int) []byte {
	if n <= 0 || start < 0 || start >= len(s) {
		return nil
	}
	end := start + n
	if end > len(s) {
		end = len(s)
	}
	return []byte(s[start:end])
}

func danglingBaseAdjustmentKcal(b byte) float64 {
	switch b {
	case 'G', 'C':
		return -0.08
	case 'A', 'T':
		return -0.05
	default:
		return 0
	}
}

func structureDenomCalPerK(cond Conditions) float64 {
	cond = cond.WithDefaults()
	denom := 200.0
	if tm, err := Tm("GCGC", "CGCG", cond.TmInput()); err == nil {
		in := cond.TmInput()
		candidate := tm.DS_Na + Rcal*math.Log(in.CT/float64(in.X))
		if candidate != 0 && !math.IsNaN(candidate) && !math.IsInf(candidate, 0) {
			denom = math.Abs(candidate)
		}
	}
	return denom
}

func normalizeStructureOptions(opts StructureOptions) StructureOptions {
	if opts.MinStem <= 0 {
		opts.MinStem = 4
	}
	if opts.MinLoop <= 0 {
		opts.MinLoop = 3
	}
	if opts.MaxBulge <= 0 {
		opts.MaxBulge = 2
	}
	if opts.MaxInternalLoop <= 0 {
		opts.MaxInternalLoop = 2
	}
	if opts.PartitionMaxCandidates <= 0 {
		opts.PartitionMaxCandidates = 256
	}
	opts.Conditions = opts.Conditions.WithDefaults()
	return opts
}

func normalizeACGTStructure(s string) (string, bool) {
	out := strings.ToUpper(strings.TrimSpace(s))
	if out == "" {
		return "", false
	}
	for i := 0; i < len(out); i++ {
		switch out[i] {
		case 'A', 'C', 'G', 'T':
		default:
			return "", false
		}
	}
	return out, true
}

func hairpinStemWC(seq string, leftStart, rightStart, stem int) bool {
	for k := 0; k < stem; k++ {
		if !wc(seq[leftStart+k], seq[rightStart+stem-1-k]) {
			return false
		}
	}
	return true
}

func hairpinLoopPenaltyKcal(loopLen int) float64 {
	if loopLen <= 0 {
		return math.Inf(1)
	}
	return loopInitiationKcal(hairpinLoopInitiation, loopLen)
}

// loopInitiation holds one ΔG°37 loop-initiation increment (kcal/mol, 1 M NaCl).
type loopInitiation struct {
	n  int
	dg float64
}

// SantaLucia & Hicks (2004), Table 4. Sizes missing from the table are
// interpolated; larger loops use Jacobson-Stockmayer extrapolation.
var (
	hairpinLoopInitiation = []loopInitiation{
		{3, 3.5},
		{4, 3.5},
		{5, 3.3},
		{6, 4.0},
		{7, 4.2},
		{8, 4.3},
		{9, 4.5},
		{10, 4.6},
		{12, 5.0},
		{14, 5.1},
		{16, 5.3},
		{18, 5.5},
		{20, 5.7},
		{25, 6.1},
		{30, 6.3},
	}
	internalLoopInitiation = []loopInitiation{
		{3, 3.2},
		{4, 3.6},
		{5, 4.0},
		{6, 4.4},
		{7, 4.6},
		{8, 4.8},
		{9, 4.9},
		{10, 4.9},
		{12, 5.2},
		{14, 5.4},
		{16, 5.6},
		{18, 5.8},
		{20, 5.9},
		{25, 6.3},
		{30, 6.6},
	}
	bulgeLoopInitiation = []loopInitiation{
		{1, 4.0},
		{2, 2.9},
		{3, 3.2},
		{4, 3.3},
		{5, 3.5},
		{6, 3.7},
		{7, 3.9},
		{8, 4.1},
		{9, 4.3},
		{10, 4.5},
		{12, 4.8},
		{14, 5.0},
		{16, 5.2},
		{18, 5.3},
		{20, 5.6},
		{25, 5.9},
		{30, 5.9},
	}
)

func loopInitiationKcal(table []loopInitiation, n int) float64 {
	if n <= table[0].n {
		return table[0].dg
	}
	for i := 1; i < len(table); i++ {
		if n > table[i].n {
			continue
		}
		lo, hi := table[i-1], table[i]
		return lo.dg + (hi.dg-lo.dg)*float64(n-lo.n)/float64(hi.n-lo.n)
	}
	last := table[len(table)-1]
	return last.dg + 2.44*Rcal*310.15/1000.0*math.Log(float64(n)/float64(last.n))
}

// stackParams returns the Watson-Crick nearest-neighbor terms of the top-strand
// step 5'-ab-3' paired with its complement.
func stackParams(a, b byte) (NNParams, bool) {
	top := string([]byte{a, b})
	bot, ok := compStrict(top)
	if !ok {
		return NNParams{}, false
	}
	if prm, ok := dimerParams[top+"/"+bot]; ok {
		return prm, true
	}
	prm, ok := dimerParams[reverse2(top)+"/"+reverse2(bot)]
	return prm, ok
}

func reverseStructure(s string) string {
	b := []byte(s)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return string(b)
}

func betterStructureResult(cand, best StructureResult) bool {
	if cand.StemLen == 0 {
		return false
	}
	if best.StemLen == 0 {
		return true
	}
	if cand.DeltaGAtAnnealKcal < best.DeltaGAtAnnealKcal-1e-9 {
		return true
	}
	if math.Abs(cand.DeltaGAtAnnealKcal-best.DeltaGAtAnnealKcal) <= 1e-9 {
		if cand.BothThreePrimeAnchor != best.BothThreePrimeAnchor {
			return cand.BothThreePrimeAnchor
		}
		if cand.ThreePrimeAnchored != best.ThreePrimeAnchored {
			return cand.ThreePrimeAnchored
		}
		return cand.StemLen > best.StemLen
	}
	return false
}

func hairpinPartitionCandidates(seq5to3 string, opts StructureOptions) ([]StructureResult, error) {
	opts = normalizeStructureOptions(opts)
	seq, ok := normalizeACGTStructure(seq5to3)
	if !ok {
		return nil, errors.New("hairpin: sequence must be A/C/G/T")
	}
	out := make([]StructureResult, 0)
	if len(seq) < 2*opts.MinStem+opts.MinLoop {
		return out, nil
	}

	for i := 0; i <= len(seq)-opts.MinStem-opts.MinLoop-opts.MinStem; i++ {
		for j := i + opts.MinStem + opts.MinLoop; j <= len(seq)-opts.MinStem; j++ {
			maxStem := len(seq) - j
			if byLoop := j - i - opts.MinLoop; byLoop < maxStem {
				maxStem = byLoop
			}
			for stem := opts.MinStem; stem <= maxStem; stem++ {
				if !hairpinStemWC(seq, i, j, stem) {
					continue
				}
				loopLen := j - (i + stem)
				top := seq[i : i+stem]
				target3 := reverseStructure(seq[j : j+stem])
				cand, err := stemThermo(StructureHairpin, top, target3, opts.Conditions, loopLen)
				if err != nil {
					continue
				}
				cand.AStart, cand.AEnd = i, i+stem
				cand.BStart, cand.BEnd = j, j+stem
				cand.ThreePrimeAnchored = cand.AEnd == len(seq) || cand.BEnd == len(seq)
				out = appendPartitionCandidate(out, cand, opts)
			}
		}
	}

	for i := 0; i < len(seq); i++ {
		for j := i + opts.MinStem + opts.MinLoop; j < len(seq); j++ {
			rightArm := seq[j:]
			target3 := reverseStructure(rightArm)
			for _, cand := range enumerateGappedStemCandidates(seq, target3, i, 0, opts) {
				loopLen := j - cand.aEnd()
				if loopLen < opts.MinLoop || cand.bEnd() > len(target3) {
					continue
				}
				res, err := gappedStemThermo(StructureHairpin, seq, target3, cand, opts.Conditions, loopLen)
				if err != nil {
					continue
				}
				res.AStart, res.AEnd = cand.aStart, cand.aEnd()
				res.BStart, res.BEnd = j+len(rightArm)-cand.bEnd(), j+len(rightArm)-cand.bStart
				res.ThreePrimeAnchored = res.AEnd == len(seq) || res.BEnd == len(seq)
				out = appendPartitionCandidate(out, res, opts)
			}
		}
	}
	return out, nil
}

func bestDimerPartition(a5to3, b5to3 string, opts StructureOptions, kind string) (StructureResult, bool, error) {
	candidates, err := dimerPartitionCandidates(a5to3, b5to3, opts, kind)
	if err != nil {
		return StructureResult{}, false, err
	}
	return partitionStructureEnsemble(candidates, normalizeStructureOptions(opts).Conditions)
}

func dimerPartitionCandidates(a5to3, b5to3 string, opts StructureOptions, kind string) ([]StructureResult, error) {
	opts = normalizeStructureOptions(opts)
	a, okA := normalizeACGTStructure(a5to3)
	b, okB := normalizeACGTStructure(b5to3)
	if !okA || !okB {
		return nil, errors.New("dimer: sequences must be A/C/G/T")
	}
	out := make([]StructureResult, 0)
	if len(a) < opts.MinStem || len(b) < opts.MinStem {
		return out, nil
	}

	bTarget3 := reverseStructure(b)
	for i := 0; i <= len(a)-opts.MinStem; i++ {
		for j := 0; j <= len(bTarget3)-opts.MinStem; j++ {
			run := 0
			for i+run < len(a) && j+run < len(bTarget3) && wc(a[i+run], bTarget3[j+run]) {
				run++
			}
			if run < opts.MinStem {
				continue
			}
			for stem := opts.MinStem; stem <= run; stem++ {
				cand, err := stemThermo(kind, a[i:i+stem], bTarget3[j:j+stem], opts.Conditions, 0)
				if err != nil {
					continue
				}
				cand.AStart, cand.AEnd = i, i+stem
				cand.BStart, cand.BEnd = len(b)-(j+stem), len(b)-j
				a3 := cand.AEnd == len(a)
				b3 := cand.BEnd == len(b)
				cand.ThreePrimeAnchored = a3 || b3
				cand.BothThreePrimeAnchor = a3 && b3
				out = appendPartitionCandidate(out, cand, opts)
			}
		}
	}

	for i := 0; i < len(a); i++ {
		for j := 0; j < len(bTarget3); j++ {
			for _, cand := range enumerateGappedStemCandidates(a, bTarget3, i, j, opts) {
				if cand.aEnd() > len(a) || cand.bEnd() > len(bTarget3) {
					continue
				}
				res, err := gappedStemThermo(kind, a, bTarget3, cand, opts.Conditions, 0)
				if err != nil {
					continue
				}
				res.AStart, res.AEnd = cand.aStart, cand.aEnd()
				res.BStart, res.BEnd = len(b)-cand.bEnd(), len(b)-cand.bStart
				a3 := res.AEnd == len(a)
				b3 := res.BEnd == len(b)
				res.ThreePrimeAnchored = a3 || b3
				res.BothThreePrimeAnchor = a3 && b3
				out = appendPartitionCandidate(out, res, opts)
			}
		}
	}
	return out, nil
}

func appendPartitionCandidate(out []StructureResult, cand StructureResult, opts StructureOptions) []StructureResult {
	if cand.StemLen == 0 || math.IsNaN(cand.DeltaGAtAnnealKcal) || math.IsInf(cand.DeltaGAtAnnealKcal, 0) {
		return out
	}
	out = append(out, cand)
	if opts.PartitionMaxCandidates > 0 && len(out) >= opts.PartitionMaxCandidates {
		return out[:opts.PartitionMaxCandidates]
	}
	return out
}

func partitionStructureEnsemble(candidates []StructureResult, cond Conditions) (StructureResult, bool, error) {
	if len(candidates) == 0 {
		return StructureResult{}, false, nil
	}
	cond = cond.WithDefaults()
	best := candidates[0]
	minDG := candidates[0].DeltaGAtAnnealKcal
	for _, cand := range candidates[1:] {
		if betterStructureResult(cand, best) {
			best = cand
		}
		if cand.DeltaGAtAnnealKcal < minDG {
			minDG = cand.DeltaGAtAnnealKcal
		}
	}

	rt := (Rcal / 1000.0) * (cond.AnnealC + 273.15)
	if rt <= 0 || math.IsNaN(rt) || math.IsInf(rt, 0) {
		rt = (Rcal / 1000.0) * 333.15
	}
	partition := 0.0
	bestWeightNumerator := 0.0
	for _, cand := range candidates {
		w := math.Exp(-(cand.DeltaGAtAnnealKcal - minDG) / rt)
		partition += w
		if sameStructureCoordinates(cand, best) && cand.DeltaGAtAnnealKcal == best.DeltaGAtAnnealKcal {
			bestWeightNumerator += w
		}
	}
	if partition <= 0 || math.IsNaN(partition) || math.IsInf(partition, 0) {
		return best, true, nil
	}
	ensembleDG := minDG - rt*math.Log(partition)
	best.Model = StructureModelPartitionV1
	best.EnsembleDeltaGAtAnnealKcal = ensembleDG
	best.PartitionFunction = partition
	best.EnsembleWeight = bestWeightNumerator / partition
	best.EnsembleCandidateCount = len(candidates)
	best.DeltaGAtAnnealKcal = ensembleDG
	best.AnnealMarginC = best.TmC - cond.AnnealC
	return best, true, nil
}

func sameStructureCoordinates(a, b StructureResult) bool {
	return a.Kind == b.Kind && a.AStart == b.AStart && a.AEnd == b.AEnd && a.BStart == b.BStart && a.BEnd == b.BEnd && a.StemLen == b.StemLen && a.SegmentCount == b.SegmentCount
}

type hairpinDPPartitionResult struct {
	cellCount                  int
	stateCount                 int
	partitionFunction          float64
	expectedPairs              float64
	mfeDeltaGAtAnnealKcal      float64
	ensembleDeltaGAtAnnealKcal float64
}

type hairpinDPCell struct {
	z        float64
	pairMass float64
	mfe      float64
	states   int
}

func hairpinDPPartition(seq string, opts StructureOptions) hairpinDPPartitionResult {
	n := len(seq)
	if n == 0 {
		return hairpinDPPartitionResult{}
	}
	cond := opts.Conditions.WithDefaults()
	tempK := cond.AnnealC + 273.15
	rt := (Rcal / 1000.0) * tempK
	if rt <= 0 || math.IsNaN(rt) || math.IsInf(rt, 0) {
		rt = (Rcal / 1000.0) * 333.15
	}

	cells := make([][]hairpinDPCell, n)
	for i := range cells {
		cells[i] = make([]hairpinDPCell, n)
		for j := range cells[i] {
			cells[i][j] = hairpinDPCell{z: 1, mfe: 0}
		}
	}

	cellCount := 0
	for span := 1; span < n; span++ {
		for i := 0; i+span < n; i++ {
			j := i + span
			cellCount++
			z := dpZ(cells, i, j-1)
			pairMass := dpPairMass(cells, i, j-1)
			mfe := dpMFE(cells, i, j-1)
			states := dpStates(cells, i, j-1)

			if j-i > opts.MinLoop {
				for k := i; k <= j-opts.MinLoop-1; k++ {
					if !wc(seq[k], seq[j]) {
						continue
					}
					bpDG := hairpinDPBasePairDeltaGKcal(seq[k], seq[j])
					w := structureBoltzmannWeight(bpDG, tempK)
					leftZ := dpZ(cells, i, k-1)
					insideZ := dpZ(cells, k+1, j-1)
					termZ := w * leftZ * insideZ
					if termZ <= 0 || math.IsNaN(termZ) || math.IsInf(termZ, 0) {
						continue
					}
					z += termZ
					pairMass += termZ * (1 + dpPairMass(cells, i, k-1)/leftZ + dpPairMass(cells, k+1, j-1)/insideZ)
					candidateMFE := bpDG + dpMFE(cells, i, k-1) + dpMFE(cells, k+1, j-1)
					if candidateMFE < mfe {
						mfe = candidateMFE
					}
					states += 1 + dpStates(cells, i, k-1) + dpStates(cells, k+1, j-1)
				}
			}
			cells[i][j] = hairpinDPCell{z: z, pairMass: pairMass, mfe: mfe, states: states}
		}
	}

	z := dpZ(cells, 0, n-1)
	out := hairpinDPPartitionResult{
		cellCount:             cellCount,
		stateCount:            dpStates(cells, 0, n-1),
		partitionFunction:     z,
		expectedPairs:         dpPairMass(cells, 0, n-1) / z,
		mfeDeltaGAtAnnealKcal: dpMFE(cells, 0, n-1),
	}
	if z > 1 {
		out.ensembleDeltaGAtAnnealKcal = -rt * math.Log(z)
	}
	return out
}

func mergeHairpinDPEnsemble(dst *StructureResult, dp hairpinDPPartitionResult) {
	if dst == nil || dp.partitionFunction <= 1 || dp.stateCount <= 0 {
		return
	}
	dst.DPCellCount = dp.cellCount
	dst.DPStateCount = dp.stateCount
	dst.DPExpectedPairs = dp.expectedPairs
	dst.DPMFEDeltaGAtAnnealKcal = dp.mfeDeltaGAtAnnealKcal
	dst.DPEnsembleDeltaGAtAnnealKcal = dp.ensembleDeltaGAtAnnealKcal
	// Diagnostics only. The DP uses flat per-pair energies with no stacking or loop
	// terms, so its ensemble ΔG is far too favorable to be used for scoring. The
	// candidate ensemble already computed for dst stays authoritative.
}

func dpZ(cells [][]hairpinDPCell, i, j int) float64 {
	if i > j || i < 0 || j < 0 || i >= len(cells) || j >= len(cells) {
		return 1
	}
	z := cells[i][j].z
	if z <= 0 || math.IsNaN(z) || math.IsInf(z, 0) {
		return 1
	}
	return z
}

func dpPairMass(cells [][]hairpinDPCell, i, j int) float64 {
	if i > j || i < 0 || j < 0 || i >= len(cells) || j >= len(cells) {
		return 0
	}
	return cells[i][j].pairMass
}

func dpMFE(cells [][]hairpinDPCell, i, j int) float64 {
	if i > j || i < 0 || j < 0 || i >= len(cells) || j >= len(cells) {
		return 0
	}
	return cells[i][j].mfe
}

func dpStates(cells [][]hairpinDPCell, i, j int) int {
	if i > j || i < 0 || j < 0 || i >= len(cells) || j >= len(cells) {
		return 0
	}
	return cells[i][j].states
}

func structureBoltzmannWeight(deltaGKcal, tempK float64) float64 {
	if tempK <= 0 || math.IsNaN(deltaGKcal) || math.IsInf(deltaGKcal, 0) {
		return 0
	}
	rt := (Rcal / 1000.0) * tempK
	if rt <= 0 {
		return 0
	}
	x := -deltaGKcal / rt
	if x > 700 {
		x = 700
	}
	if x < -700 {
		x = -700
	}
	return math.Exp(x)
}

func hairpinDPBasePairDeltaGKcal(a, b byte) float64 {
	if !wc(a, b) {
		return math.Inf(1)
	}
	if (a == 'G' && b == 'C') || (a == 'C' && b == 'G') {
		return -2.2
	}
	return -1.1
}
