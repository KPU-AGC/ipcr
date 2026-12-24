package thermo

import (
	"math/rand"
	"testing"
)

// Adding a neighboring mismatch must never make a duplex look more stable.
func TestAdjacentMismatchesNeverCostLessThanOne(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	const n = 22
	other := func(b byte) byte {
		for {
			if c := "ACGT"[r.Intn(4)]; c != b {
				return c
			}
		}
	}
	penalty := func(p string, target []byte) float64 {
		res, err := ImperfectDuplex(p, string(target), DefaultConditions())
		if err != nil {
			t.Fatal(err)
		}
		return res.MismatchPenaltyC
	}
	for trial := 0; trial < 5000; trial++ {
		pb := make([]byte, n)
		for i := range pb {
			pb[i] = "ACGT"[r.Intn(4)]
		}
		p := string(pb)
		perfect, _ := compStrict(p)
		size := 2 + r.Intn(3)
		start := r.Intn(n - size + 1)
		run := []byte(perfect)
		for i := start; i < start+size; i++ {
			run[i] = other(perfect[i])
		}
		got := penalty(p, run)
		for i := start; i < start+size; i++ {
			one := []byte(perfect)
			one[i] = run[i]
			if single := penalty(p, one); got < single-1e-9 {
				t.Fatalf("%s: mismatches [%d,%d) cost %.2f °C but %d alone costs %.2f °C", p, start, start+size, got, i, single)
			}
		}
	}
}
