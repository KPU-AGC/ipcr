package thermo

const (
	// MismatchSourceTandemLoop labels mismatches scored as part of a run of
	// adjacent mismatches rather than one base at a time.
	MismatchSourceTandemLoop MismatchLookupSource = "tandem-loop-ddg"

	MismatchParameterSetTandemLoopV1 = "ipcr-tandem-loop-v1"

	tandemMismatchCitation = "SantaLucia & Hicks 2004 Table 4 (internal-loop initiation) + Table 1 (Watson-Crick stacks)"
	tandemMismatchNote     = "Adjacent mismatches: internal-loop initiation plus lost Watson-Crick stacks at 37 °C, or lost stacks alone at a duplex end; never less than the worst member mismatch in isolation. Loop terminal-mismatch bonuses are not modeled."
)

// tandemShare is one mismatch's part of a run's ΔΔG°37. The whole run uses its
// largest position multiplier so that adding a mismatch cannot lower the total.
type tandemShare struct {
	deltaG     float64
	multiplier float64
}

// tandemMismatches scores every run of two or more adjacent mismatches. The
// single-mismatch triplets assume Watson-Crick neighbors, so they do not apply
// inside such runs.
func tandemMismatches(p, t string, opts ImperfectDuplexOptions) map[int]tandemShare {
	var shares map[int]tandemShare
	n := len(p)
	for start := 0; start < n; start++ {
		if wc(p[start], t[start]) {
			continue
		}
		end := start
		for end < n && !wc(p[end], t[end]) {
			end++
		}
		if size := end - start; size >= 2 {
			dg := tandemDeltaG37(p, t, start, end)
			mult := 0.0
			for i := start; i < end; i++ {
				if m := opts.posMultiplier(i, n); m > mult {
					mult = m
				}
			}
			if shares == nil {
				shares = make(map[int]tandemShare, size)
			}
			for i := start; i < end; i++ {
				shares[i] = tandemShare{deltaG: dg / float64(size), multiplier: mult}
			}
		}
		start = end
	}
	return shares
}

// tandemDeltaG37 returns the ΔΔG°37 of mismatches [start, end) relative to the
// perfect duplex.
func tandemDeltaG37(p, t string, start, end int) float64 {
	n := len(p)
	dg := 0.0
	if start > 0 && end < n {
		dg = loopInitiationKcal(internalLoopInitiation, 2*(end-start))
	}
	for k := start - 1; k < end; k++ {
		if k < 0 || k+1 >= n {
			continue
		}
		if prm, ok := stackParams(p[k], p[k+1]); ok {
			dg -= prm.DH - 310.15*prm.DS/1000.0
		}
	}
	// Floor: the run cannot cost less than any of its mismatches on its own.
	perfect, _ := compStrict(p)
	for i := start; i < end; i++ {
		if single, ok := LookupDeltaG(mismatchAt(p, i-1), p[i], mismatchAt(p, i+1),
			mismatchAt(perfect, i-1), t[i], mismatchAt(perfect, i+1)); ok && single > dg {
			dg = single
		}
	}
	return dg
}
