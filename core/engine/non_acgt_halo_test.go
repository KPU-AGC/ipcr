package engine

import (
	"bytes"
	"ipcr-core/primer"
	"math/rand"
	"reflect"
	"testing"
)

func TestNonACGTRangesTreatLowercaseACGTAsCanonical(t *testing.T) {
	got := nonACGTRanges([]byte("aaNaaRRtt"))
	want := []seqRange{{start: 2, end: 3}, {start: 5, end: 7}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ranges = %#v, want %#v", got, want)
	}
}

func TestMatchableHaloRangesMergeAndSkipRunInteriors(t *testing.T) {
	// Overlapping halos of nearby single bytes merge into one range.
	got := matchableHaloRanges(6, 1, []seqRange{{5, 6}, {7, 8}})
	if want := []seqRange{{0, 8}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ranges = %#v, want %#v", got, want)
	}
	// Windows holding more than maxMM bytes of a long run cannot match.
	got = matchableHaloRanges(20, 2, []seqRange{{100, 5_000_100}})
	if want := []seqRange{{81, 83}, {5_000_098, 5_000_100}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ranges = %#v, want %#v", got, want)
	}
}

// With HitCap set, a sequence containing N must give the same matches as a
// capped full scan, without falling back to one.
func TestHitCapWithNonACGTMatchesBruteForce(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	const alphabet = "ACGTACGTACGTN"
	for trial := 0; trial < 3000; trial++ {
		seq := make([]byte, 80+r.Intn(200))
		for i := range seq {
			seq[i] = alphabet[r.Intn(len(alphabet))]
		}
		if r.Intn(2) == 0 { // one longer gap
			at := r.Intn(len(seq) - 15)
			copy(seq[at:], bytes.Repeat([]byte("N"), 1+r.Intn(15)))
		}
		site := func() string {
			b := make([]byte, 5+r.Intn(4))
			for i := range b {
				b[i] = "ACGT"[r.Intn(4)]
			}
			return string(b)
		}
		pairs := []primer.Pair{{ID: "p", Forward: site(), Reverse: site()}}
		eng := New(Config{MaxMM: 1 + r.Intn(3), TerminalWindow: r.Intn(4), HitCap: r.Intn(6), SeedLen: 4})
		assertProductMultisetEqual(t, eng.SimulateBatch("s", seq, pairs), eng.SimulateBatchBruteForce("s", seq, pairs))
	}
}

func TestHitCapIgnoresSitesRejectedByTerminalWindow(t *testing.T) {
	// "CCTACC" is rc(reverse) with a mismatch under the primer's 3' base.
	seq := []byte("CCTACCAACCTACCAAACGTACAAAAGGTACC")
	pair := primer.Pair{ID: "p", Forward: "ACGTAC", Reverse: "GGTACC"}
	for _, seedLen := range []int{-1, 6} { // unseeded fallback and seeded scan
		eng := New(Config{MaxMM: 1, TerminalWindow: 3, HitCap: 1, SeedLen: seedLen, MaxLen: 100})
		if got := eng.Simulate("s", seq, pair); len(got) != 1 {
			t.Fatalf("seedLen %d: got %d products, want 1", seedLen, len(got))
		}
		if !eng.HitCapReached() {
			t.Fatalf("seedLen %d: HitCapReached = false", seedLen)
		}
	}
}

func TestSimulateCompiledUsesNonACGTHaloForSeededOrientation(t *testing.T) {
	pairs := []primer.Pair{{
		ID:      "reference_n_inside_seed",
		Forward: "ACGTAC",
		Reverse: "GGTACC",
	}}
	seq := []byte("TTTACNTACAAAAGGTACCTTT")

	eng := New(Config{MaxMM: 1, TerminalWindow: 0, MinLen: 1, MaxLen: 100, SeedLen: 6})
	cp := eng.CompilePanel(pairs)
	if !compiledHas(cp.Have, 0, 'A') {
		t.Fatalf("expected forward primer to be seeded: %+v", cp.SeedPatterns)
	}

	got := eng.SimulateCompiled("seq", seq, cp)
	want := eng.SimulateBatchBruteForce("seq", seq, pairs)
	assertProductMultisetEqual(t, got, want)
	if len(got) == 0 {
		t.Fatal("expected product with reference N accepted as one mismatch")
	}
}
