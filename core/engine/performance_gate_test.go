package engine

import (
	"ipcr-core/primer"
	"testing"
)

func TestApproximateSeedRegressionGates(t *testing.T) {
	fixture := makeEngineBenchFixture(16, 20000, true, false)
	eng := New(Config{MaxMM: 1, TerminalWindow: 0, MinLen: 100, MaxLen: 240, SeedLen: 12})
	cp := eng.CompilePanel(fixture.pairs)

	for i, s := range cp.sites {
		if !s.seeded {
			t.Fatalf("expected site %d (%s) to be seeded", i, s.pat)
		}
	}
}

func TestApproximateSeedVariantExplosionFallsBackPerOrientation(t *testing.T) {
	pairs := []primer.Pair{
		{ID: "variant_cap", Forward: "NNNNNNNNNNNN", Reverse: "ACGTACGTACGT"},
		{ID: "ordinary", Forward: "ACGTACGTACGT", Reverse: "TGCATGCATGCA"},
	}

	eng := New(Config{MaxMM: 2, TerminalWindow: 0, MinLen: 1, MaxLen: 100, SeedLen: 12})
	cp := eng.CompilePanel(pairs)

	for pair, want := range [][sitesPerPair]bool{
		{siteFwdA: false, siteFwdB: true, siteRevA: false, siteRevB: true},
		{true, true, true, true},
	} {
		for orientation, id := range cp.siteOf[pair] {
			if got := cp.sites[id].seeded; got != want[orientation] {
				t.Errorf("pair %d orientation %d: seeded = %t, want %t", pair, orientation, got, want[orientation])
			}
		}
	}
}

func TestApproximateSeedBenchmarkWorkloadMatchesBruteForce(t *testing.T) {
	fixture := makeEngineBenchFixture(12, 20000, true, true)
	eng := New(Config{MaxMM: 2, TerminalWindow: 0, MinLen: 100, MaxLen: 240, SeedLen: 12})
	cp := eng.CompilePanel(fixture.pairs)

	got := eng.SimulateCompiled("bench", fixture.seq, cp)
	want := eng.SimulateBatchBruteForce("bench", fixture.seq, fixture.pairs)
	assertProductMultisetEqual(t, got, want)
}
