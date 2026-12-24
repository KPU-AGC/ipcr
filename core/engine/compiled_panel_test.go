// core/engine/compiled_panel_test.go
package engine

import (
	"errors"
	"ipcr-core/primer"
	"testing"
)

var errForEachCompiledProductTest = errors.New("stop streaming")

func TestSimulateCompiledMatchesBruteForceOracle(t *testing.T) {
	pairs := []primer.Pair{
		{
			ID:         "exact",
			Forward:    "ACGTAC",
			Reverse:    "GGTACC",
			MinProduct: 6,
			MaxProduct: 60,
		},
		{
			ID:         "ambiguous",
			Forward:    "ACRTAC",
			Reverse:    "GGNACC",
			MinProduct: 6,
			MaxProduct: 60,
		},
	}
	seqs := map[string][]byte{
		"forward": []byte("TTTACGTACAAAAGGTACCTTT"),
		"revcomp": []byte("TTTGGTACCAAAAGTACGTTTT"),
		"mixed":   []byte("TTTTCGTACAAAAGGTACCTTTGGNACC"),
	}

	for _, cfg := range []Config{
		{MaxMM: 0, TerminalWindow: 0, MinLen: 6, MaxLen: 60, SeedLen: 4, NeedSites: true},
		{MaxMM: 1, TerminalWindow: 0, MinLen: 6, MaxLen: 60, SeedLen: 4, NeedSites: true},
		{MaxMM: 1, TerminalWindow: 3, MinLen: 6, MaxLen: 60, SeedLen: 4, NeedSites: true},
		{MaxMM: 2, TerminalWindow: 3, MinLen: 6, MaxLen: 60, SeedLen: 4, NeedSites: true},
	} {
		eng := New(cfg)
		cp := eng.CompilePanel(pairs)
		for seqID, seq := range seqs {
			got := eng.SimulateCompiled(seqID, seq, cp)
			want := eng.SimulateBatchBruteForce(seqID, seq, pairs)
			assertProductMultisetEqual(t, got, want)
		}
	}
}

func TestSimulateCompiledWithScratchMatchesBruteForceAcrossReuse(t *testing.T) {
	pairs := []primer.Pair{{
		ID:         "reuse",
		Forward:    "ACGTAC",
		Reverse:    "GGTACC",
		MinProduct: 6,
		MaxProduct: 60,
	}}
	eng := New(Config{MaxMM: 1, TerminalWindow: 0, MinLen: 6, MaxLen: 60, SeedLen: 4})
	cp := eng.CompilePanel(pairs)
	scratch := eng.NewSimulationScratch(cp)

	seqs := map[string][]byte{
		"first":  []byte("TTTACGTACAAAAGGTACCTTT"),
		"second": []byte("TTTACGTATAAAAGGTACCTTT"),
		"third":  []byte("TTTGGTACCAAAAGTACGTTTT"),
	}
	for seqID, seq := range seqs {
		got := eng.SimulateCompiledWithScratch(seqID, seq, cp, scratch)
		want := eng.SimulateBatchBruteForce(seqID, seq, pairs)
		assertProductMultisetEqual(t, got, want)
	}
}

func TestForEachCompiledProductMatchesSimulateCompiledAcrossReuse(t *testing.T) {
	pairs := []primer.Pair{{
		ID:         "stream",
		Forward:    "ACGTAC",
		Reverse:    "GGTACC",
		MinProduct: 6,
		MaxProduct: 60,
	}}
	eng := New(Config{MaxMM: 1, TerminalWindow: 0, MinLen: 6, MaxLen: 60, SeedLen: 4})
	cp := eng.CompilePanel(pairs)
	scratch := eng.NewSimulationScratch(cp)

	seqs := map[string][]byte{
		"first":  []byte("TTTACGTACAAAAGGTACCTTT"),
		"second": []byte("TTTACGTATAAAAGGTACCTTT"),
		"third":  []byte("TTTGGTACCAAAAGTACGTTTT"),
	}
	for seqID, seq := range seqs {
		var got []Product
		if err := eng.ForEachCompiledProduct(seqID, seq, cp, scratch, func(p Product) error {
			got = append(got, p)
			return nil
		}); err != nil {
			t.Fatalf("ForEachCompiledProduct error: %v", err)
		}
		want := eng.SimulateCompiled(seqID, seq, cp)
		assertProductMultisetEqual(t, got, want)
	}
}

func TestForEachCompiledProductMatchesSimulateCompiled(t *testing.T) {
	pairs := []primer.Pair{{
		ID:         "stream",
		Forward:    "ACGTAC",
		Reverse:    "GGTACC",
		MinProduct: 6,
		MaxProduct: 60,
	}}
	eng := New(Config{MaxMM: 1, TerminalWindow: 0, MinLen: 6, MaxLen: 60, SeedLen: 4})
	cp := eng.CompilePanel(pairs)
	scratch := eng.NewSimulationScratch(cp)
	seq := []byte("TTTACGTATAAAAGGTACCTTT")

	var got []Product
	err := eng.ForEachCompiledProduct("seq", seq, cp, scratch, func(p Product) error {
		got = append(got, p)
		return nil
	})
	if err != nil {
		t.Fatalf("ForEachCompiledProduct error: %v", err)
	}
	want := eng.SimulateCompiled("seq", seq, cp)
	assertProductMultisetEqual(t, got, want)
}

func TestForEachCompiledProductPropagatesEmitError(t *testing.T) {
	pairs := []primer.Pair{{
		ID:         "stream_error",
		Forward:    "ACGTAC",
		Reverse:    "GGTACC",
		MinProduct: 6,
		MaxProduct: 60,
	}}
	eng := New(Config{MaxMM: 0, TerminalWindow: 0, MinLen: 6, MaxLen: 60, SeedLen: 4})
	cp := eng.CompilePanel(pairs)
	seq := []byte("TTTACGTACAAAAGGTACCTTT")

	errSentinel := errForEachCompiledProductTest
	err := eng.ForEachCompiledProduct("seq", seq, cp, nil, func(Product) error {
		return errSentinel
	})
	if err != errSentinel {
		t.Fatalf("ForEachCompiledProduct error = %v, want %v", err, errSentinel)
	}
}

func TestCompilePanelSnapshotsPairsAndConfig(t *testing.T) {
	pairs := []primer.Pair{{
		ID:         "snapshot",
		Forward:    "ACGTAC",
		Reverse:    "GGTACC",
		MinProduct: 6,
		MaxProduct: 60,
	}}
	eng := New(Config{MaxMM: 0, TerminalWindow: 0, MinLen: 6, MaxLen: 60, SeedLen: 4})
	cp := eng.CompilePanel(pairs)

	pairs[0].ID = "mutated"
	pairs[0].Forward = "AAAAAA"
	eng.SetHitCap(1)

	seq := []byte("TTTACGTACAAAAGGTACCTTT")
	got := eng.SimulateCompiled("seq", seq, cp)
	want := New(cp.Cfg).SimulateBatchBruteForce("seq", seq, cp.Pairs)
	assertProductMultisetEqual(t, got, want)
	if len(got) == 0 {
		t.Fatal("expected products from snapshotted compiled panel")
	}
	for _, p := range got {
		if p.ExperimentID != "snapshot" {
			t.Fatalf("compiled panel did not snapshot pair metadata: got %q", p.ExperimentID)
		}
	}
}

func TestCompilePanelSharesSitesBetweenPairs(t *testing.T) {
	pairs := []primer.Pair{
		{ID: "p1", Forward: "ACGTAC", Reverse: "GGTACC", MinProduct: 6, MaxProduct: 60},
		{ID: "p2", Forward: "ACGTAC", Reverse: "GGTACC", MinProduct: 6, MaxProduct: 60},
		{ID: "self", Forward: "ACGTAC", Reverse: "ACGTAC"},
	}
	eng := New(Config{MinLen: 6, MaxLen: 60, SeedLen: 4})
	cp := eng.CompilePanel(pairs)
	if len(cp.sites) != 4 { // two primers, each as given and reverse-complemented
		t.Fatalf("got %d sites, want 4", len(cp.sites))
	}
	seen := map[string]bool{}
	for _, product := range eng.SimulateCompiled("seq", []byte("TTTACGTACAAAAGGTACCTTT"), cp) {
		seen[product.ExperimentID] = true
	}
	if !seen["p1"] || !seen["p2"] {
		t.Fatalf("a pair sharing sites lost its products: %v", seen)
	}
}
