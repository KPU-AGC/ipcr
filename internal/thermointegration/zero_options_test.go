package thermointegration

import (
	"bytes"
	"ipcr/internal/thermoapp"
	"os"
	"strings"
	"testing"
)

func TestThermo_ZeroValuedOptionsAreHonored(t *testing.T) {
	const fwd, rev = "AGCTTGACCATGGTCCATCA", "GGATCCTTAGCAGTCGATTC"
	fa := writeFA2(t, "thermo_zero_opts.fa", ">s\n"+fwd+strings.Repeat("ACGT", 200)+rcForIntegration(rev)+"\n")
	t.Cleanup(func() { _ = os.Remove(fa) })
	base := []string{"--forward", fwd, "--reverse", rev, "--self=false", "--score-profile", "gel", fa}
	def := firstScoreFromTSV(t, runThermo(t, base))
	for _, opt := range []string{"--ext-weight", "--ext-alpha", "--length-max-pen", "--length-steep", "--length-knee-bp", "--bind-weight", "--band-mass-weight"} {
		if got := firstScoreFromTSV(t, runThermo(t, append([]string{opt, "0"}, base...))); got == def {
			t.Errorf("%s 0 left the score at its default %g", opt, def)
		}
	}
	for _, bad := range [][]string{{"--na", "0mM"}, {"--primer-conc", "0nM"}, {"--anneal-temp", "0"}} {
		var out, errB bytes.Buffer
		if code := thermoapp.Run(append(bad, base...), &out, &errB); code != 2 {
			t.Errorf("%v: exit %d, want 2", bad, code)
		}
	}
}
