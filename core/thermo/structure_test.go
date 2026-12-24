package thermo

import "testing"

func TestBestHairpinFindsNearestNeighborStem(t *testing.T) {
	got, ok, err := BestHairpin("GCGCGCAAAAGCGCGC", DefaultStructureOptions(DefaultConditions()))
	if err != nil {
		t.Fatalf("BestHairpin error: %v", err)
	}
	if !ok {
		t.Fatal("expected hairpin")
	}
	if got.Kind != StructureHairpin || got.StemLen < 4 || got.LoopLen < 3 {
		t.Fatalf("unexpected hairpin result: %+v", got)
	}
}

func TestBestHairpinRejectsNoStemSequence(t *testing.T) {
	got, ok, err := BestHairpin("AAAAAAAAAAAA", DefaultStructureOptions(DefaultConditions()))
	if err != nil {
		t.Fatalf("BestHairpin error: %v", err)
	}
	if ok {
		t.Fatalf("unexpected hairpin: %+v", got)
	}
}

func TestBestSelfDimerReportsThreePrimeAnchoring(t *testing.T) {
	got, ok, err := BestSelfDimer("AAAAAGCGC", DefaultStructureOptions(DefaultConditions()))
	if err != nil {
		t.Fatalf("BestSelfDimer error: %v", err)
	}
	if !ok {
		t.Fatal("expected self-dimer")
	}
	if got.Kind != StructureSelfDimer || got.StemLen < 4 {
		t.Fatalf("unexpected self-dimer: %+v", got)
	}
	if !got.ThreePrimeAnchored {
		t.Fatalf("expected 3' anchoring, got %+v", got)
	}
}

func TestBestCrossDimerIsSymmetricInEnergy(t *testing.T) {
	opts := DefaultStructureOptions(DefaultConditions())
	ab, okAB, errAB := BestCrossDimer("TTTTTGCGC", "AAAAAGCGC", opts)
	ba, okBA, errBA := BestCrossDimer("AAAAAGCGC", "TTTTTGCGC", opts)
	if errAB != nil || errBA != nil {
		t.Fatalf("unexpected errors: %v %v", errAB, errBA)
	}
	if !okAB || !okBA {
		t.Fatalf("expected both orientations to find dimers: ab=%+v ba=%+v", ab, ba)
	}
	if diff := ab.DeltaGAtAnnealKcal - ba.DeltaGAtAnnealKcal; diff < -1e-9 || diff > 1e-9 {
		t.Fatalf("expected symmetric dimer energy, got %g vs %g", ab.DeltaGAtAnnealKcal, ba.DeltaGAtAnnealKcal)
	}
}

func TestBestCrossDimerV2ReportsBulgeCandidate(t *testing.T) {
	opts := DefaultStructureOptions(DefaultConditions())
	got, ok, err := BestCrossDimerV2("GCGCAAGCGC", "GCGCGCGC", opts)
	if err != nil {
		t.Fatalf("BestCrossDimerV2 error: %v", err)
	}
	if !ok {
		t.Fatal("expected gapped cross-dimer")
	}
	if got.Model != StructureModelStemLoopV2 {
		t.Fatalf("expected v2 model, got %+v", got)
	}
	if got.BulgeCount != 1 || got.InternalLoopCount != 0 || got.SegmentCount != 2 {
		t.Fatalf("expected one bulge in two-segment structure, got %+v", got)
	}
	if got.StemLen < 8 || got.BulgePenaltyKcal <= 0 {
		t.Fatalf("unexpected gapped-stem details: %+v", got)
	}
}

func TestBestHairpinV2ReportsInternalLoopCandidate(t *testing.T) {
	opts := DefaultStructureOptions(DefaultConditions())
	got, ok, err := bestHairpinGapped("GCGCAAGCGCTTTTGCGCTTGCGC", opts)
	if err != nil {
		t.Fatalf("bestHairpinGapped error: %v", err)
	}
	if !ok {
		t.Fatal("expected gapped hairpin")
	}
	if got.Model != StructureModelStemLoopV2 {
		t.Fatalf("expected v2 model, got %+v", got)
	}
	if got.InternalLoopCount != 1 || got.SegmentCount != 2 {
		t.Fatalf("expected one internal-loop two-segment hairpin, got %+v", got)
	}
	if got.InternalLoopPenaltyKcal <= 0 || got.LoopPenaltyKcal <= 0 {
		t.Fatalf("expected loop penalties, got %+v", got)
	}
}

func TestBestHairpinV2FindsBulgedStem(t *testing.T) {
	opts := DefaultStructureOptions(DefaultConditions())
	got, ok, err := BestHairpinV2("GCGCGCAAAAGCGTCGC", opts)
	if err != nil {
		t.Fatalf("BestHairpinV2 error: %v", err)
	}
	if !ok {
		t.Fatal("expected v2 bulged hairpin candidate")
	}
	if got.Model != StructureModelStemLoopV2 || got.BulgeCount+got.InternalLoopCount == 0 {
		t.Fatalf("expected v2 gapped hairpin metadata, got %+v", got)
	}
}

func TestBestCrossDimerV2FindsBulgedDimer(t *testing.T) {
	opts := DefaultStructureOptions(DefaultConditions())
	got, ok, err := BestCrossDimerV2("TTTTTGCGCGCGCG", "AAAAACGCGTCGCG", opts)
	if err != nil {
		t.Fatalf("BestCrossDimerV2 error: %v", err)
	}
	if !ok {
		t.Fatal("expected v2 bulged cross-dimer candidate")
	}
	if got.Model != StructureModelStemLoopV2 || got.StemLen < opts.MinStem || got.BulgeCount+got.InternalLoopCount == 0 {
		t.Fatalf("unexpected v2 cross-dimer: %+v", got)
	}
}

func TestBestStructureV2PreservesContiguousResult(t *testing.T) {
	opts := DefaultStructureOptions(DefaultConditions())
	v1, ok1, err1 := BestCrossDimer("TTTTTGCGC", "AAAAAGCGC", opts)
	v2, ok2, err2 := BestCrossDimerV2("TTTTTGCGC", "AAAAAGCGC", opts)
	if err1 != nil || err2 != nil {
		t.Fatalf("unexpected errors: %v %v", err1, err2)
	}
	if !ok1 || !ok2 {
		t.Fatalf("expected both v1 and v2 candidates: v1=%+v v2=%+v", v1, v2)
	}
	if v2.DeltaGAtAnnealKcal > v1.DeltaGAtAnnealKcal+1e-9 {
		t.Fatalf("v2 should preserve or improve v1 result: v1=%+v v2=%+v", v1, v2)
	}
}

func TestBestCrossDimerPartitionReportsEnsembleAndDPMetadata(t *testing.T) {
	opts := DefaultStructureOptions(DefaultConditions())
	got, ok, err := BestCrossDimerPartition("TTTTTGCGCG", "AAAAAGCGTCG", opts)
	if err != nil {
		t.Fatalf("BestCrossDimerPartition error: %v", err)
	}
	if !ok {
		t.Fatal("expected partition cross-dimer candidate")
	}
	if got.Model != StructureModelPartitionV1 {
		t.Fatalf("expected partition model, got %+v", got)
	}
	if got.EnsembleCandidateCount <= 0 || got.PartitionFunction <= 0 || got.EnsembleWeight <= 0 || got.EnsembleWeight > 1 {
		t.Fatalf("invalid ensemble metadata: %+v", got)
	}
	if got.EnsembleDeltaGAtAnnealKcal == 0 || got.DeltaGAtAnnealKcal != got.EnsembleDeltaGAtAnnealKcal {
		t.Fatalf("expected ensemble ΔG to be represented in result, got %+v", got)
	}
}

func TestBestHairpinPartitionAddsNonCrossingDPEnsemble(t *testing.T) {
	opts := DefaultStructureOptions(DefaultConditions())
	v2, ok2, err2 := BestHairpinV2("GCGCGCAAAAGCGTCGC", opts)
	part, okPart, errPart := BestHairpinPartition("GCGCGCAAAAGCGTCGC", opts)
	if err2 != nil || errPart != nil {
		t.Fatalf("unexpected errors: v2=%v partition=%v", err2, errPart)
	}
	if !ok2 || !okPart {
		t.Fatalf("expected both v2 and partition candidates: v2=%+v part=%+v", v2, part)
	}
	if part.Model != StructureModelPartitionV1 {
		t.Fatalf("expected partition model, got %+v", part)
	}
	if part.EnsembleCandidateCount <= 0 || part.PartitionFunction <= 0 || part.EnsembleWeight <= 0 {
		t.Fatalf("missing candidate ensemble metadata: %+v", part)
	}
	if part.DPCellCount <= 0 || part.DPStateCount <= 0 || part.DPExpectedPairs <= 0 {
		t.Fatalf("missing DP partition metadata: %+v", part)
	}
	if part.DPEnsembleDeltaGAtAnnealKcal >= 0 || part.DPMFEDeltaGAtAnnealKcal >= 0 {
		t.Fatalf("expected favorable DP ensemble/MFE terms: %+v", part)
	}
	if part.DeltaGAtAnnealKcal > v2.DeltaGAtAnnealKcal+1e-9 {
		t.Fatalf("partition ensemble should not be weaker than v2 candidate: v2=%+v part=%+v", v2, part)
	}
}

// The flat-energy DP once overrode the stem-loop ΔG and turned this ordinary
// primer into a -12 kcal/mol hairpin at 60 °C. primer3 finds no stable hairpin.
func TestHairpinPartitionDoesNotOverstabilizeOrdinaryPrimer(t *testing.T) {
	opts := DefaultStructureOptions(DefaultConditions())
	got, ok, err := BestHairpinPartition("GGATCCTTAGCAGTCGATTC", opts)
	if err != nil {
		t.Fatal(err)
	}
	if ok && got.DeltaGAtAnnealKcal < 0 {
		t.Fatalf("spurious stable hairpin: %+v", got)
	}
}

// Reference values: primer3 2.6 calc_hairpin at 50 mM Na+, 60 °C. The tolerance
// allows for terminal-mismatch and tetraloop bonuses that this model omits.
func TestBestHairpinTracksPrimer3(t *testing.T) {
	for _, tc := range []struct {
		model SaltModel
		seq   string
		dg    float64
	}{
		{SaltModelMonovalent, "GCGCGTTTTCGCGC", -2.4},
		{SaltModelMonovalent, "CATTCTGACCTTTAAGCCGGTCAATGAG", 1.3},
		// 3 mM Mg2+
		{SaltModelOwczarzy08, "GCGCGTTTTCGCGC", -3.0},
		{SaltModelOwczarzy08, "CATTCTGACCTTTAAGCCGGTCAATGAG", 0.5},
	} {
		cond := DefaultConditions()
		cond.SaltModel = tc.model
		got, ok, err := BestHairpin(tc.seq, DefaultStructureOptions(cond))
		if err != nil || !ok {
			t.Fatalf("%s: ok=%v err=%v", tc.seq, ok, err)
		}
		if d := got.DeltaGAtAnnealKcal - tc.dg; d < -0.5 || d > 2.0 {
			t.Fatalf("%s, %s: ΔG=%.2f, primer3 %.2f", tc.model, tc.seq, got.DeltaGAtAnnealKcal, tc.dg)
		}
	}
}
