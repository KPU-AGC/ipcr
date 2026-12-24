package engine

import (
	"ipcr-core/primer"
	"math/rand"
	"reflect"
	"testing"
)

func TestSeedTableFindsEveryWordOccurrence(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for k := 1; k <= 7; k++ {
		byWord := map[string][]uint32{}
		var words []seedWord
		for id := uint32(0); id < 200; id++ {
			w, code := make([]byte, k), uint32(0)
			for i := range w {
				c := uint32(r.Intn(4))
				w[i], code = "ACGT"[c], code<<2|c
			}
			byWord[string(w)] = append(byWord[string(w)], id)
			words = append(words, seedWord{code, id})
		}
		seq := make([]byte, 2000)
		for i := range seq {
			seq[i] = "ACGTACGTACGTacgtN"[r.Intn(17)]
		}
		type hit struct {
			start int
			sites []uint32
		}
		var got, want []hit
		newSeedTable(k, words).scan(seq, func(start int, sites []uint32) {
			got = append(got, hit{start, append([]uint32(nil), sites...)})
		})
		for i := 0; i+k <= len(seq); i++ {
			w := make([]byte, k)
			for j := range w {
				w[j] = seq[i+j]
				if w[j] >= 'a' {
					w[j] -= 'a' - 'A'
				}
			}
			if sites := byWord[string(w)]; sites != nil {
				want = append(want, hit{i, sites})
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("k=%d: got %d hits, want %d", k, len(got), len(want))
		}
	}
}

func TestSimulationScratchDoesNotLeakBetweenSequences(t *testing.T) {
	eng := New(Config{MinLen: 6, MaxLen: 60, SeedLen: 4})
	cp := eng.CompilePanel([]primer.Pair{{ID: "x", Forward: "ACGTAC", Reverse: "GGTACC"}})
	scratch := eng.NewSimulationScratch(cp)
	if got := eng.SimulateCompiledWithScratch("a", []byte("TTTACGTACAAAAGGTACCTTT"), cp, scratch); len(got) == 0 {
		t.Fatal("expected products in first scratch use")
	}
	if got := eng.SimulateCompiledWithScratch("b", []byte("TTTACGTACAAAACCCCCCCTTT"), cp, scratch); len(got) != 0 {
		t.Fatalf("scratch reuse leaked previous matches: %+v", got)
	}
}
