package engine

import (
	"ipcr-core/primer"
	"math/rand"
	"sort"
	"strings"
	"testing"
)

// On a circle the choice of origin is arbitrary, so rotating the template must
// not change which amplicons are found.
func TestCircularProductsDoNotDependOnOrigin(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	random := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = "ACGT"[r.Intn(4)]
		}
		return string(b)
	}
	for trial := 0; trial < 60; trial++ {
		pair := primer.Pair{ID: "p", Forward: random(9), Reverse: random(12)}
		plasmid := pair.Forward + random(10) + string(primer.RevComp([]byte(pair.Reverse))) + random(30)
		for _, seedLen := range []int{-1, 0} {
			eng := New(Config{MaxMM: trial % 3, TerminalWindow: 2, Circular: true, SeedLen: seedLen})
			var want string
			for cut := 0; cut < len(plasmid); cut++ {
				seq := []byte(plasmid[cut:] + plasmid[:cut])
				var amps []string
				for _, p := range eng.Simulate("s", seq, pair) {
					amp := ProductSequence(seq, p)
					if len(amp) != p.Length || p.Start < 0 || p.Start >= len(seq) || p.End < 1 || p.End > len(seq) {
						t.Fatalf("bad product %+v (amplicon %d bp)", p, len(amp))
					}
					amps = append(amps, p.Type+":"+amp)
				}
				sort.Strings(amps)
				got := strings.Join(amps, "\n")
				if cut == 0 {
					want = got
					if want == "" {
						t.Fatal("expected at least one product")
					}
				} else if got != want {
					t.Fatalf("trial %d seedLen %d: origin at %d changed the products\ngot:\n%s\nwant:\n%s", trial, seedLen, cut, got, want)
				}
			}
		}
	}
}

func TestCircularSitesOverlappingAcrossWrapGiveFullLengthSequence(t *testing.T) {
	// rc(reverse) ends with the first three bases of the forward primer.
	seq := []byte("TTTTTTTTGGCTAACGTCAGCTTGACCTTTTTTTT")
	pair := primer.Pair{ID: "p", Forward: "AGCTTGACC", Reverse: string(primer.RevComp([]byte("GGCTAACGTCAGC")))}
	got := New(Config{Circular: true}).Simulate("s", seq, pair)
	if len(got) != 1 {
		t.Fatalf("got %d products, want 1: %+v", len(got), got)
	}
	amp := ProductSequence(seq, got[0])
	if len(amp) != got[0].Length || !strings.HasPrefix(amp, "AGCTTGACC") || !strings.HasSuffix(amp, "GGCTAACGTCAGC") {
		t.Fatalf("length %d, sequence %q", got[0].Length, amp)
	}
}

func TestSelfPairReportsEachProductOnce(t *testing.T) {
	const oligo = "AGCTTGACC"
	seq := []byte("TTTT" + oligo + "TTTTTTTT" + string(primer.RevComp([]byte(oligo))) + "TTTT")
	got := New(Config{}).Simulate("s", seq, primer.Pair{ID: "self", Forward: oligo, Reverse: oligo})
	if len(got) != 1 {
		t.Fatalf("got %d products, want 1: %+v", len(got), got)
	}
}
