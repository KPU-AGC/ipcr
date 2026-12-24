package thermointegration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThermoReleaseDocsDeclareModelBoundaries(t *testing.T) {
	// Tests run in their package directory. Source paths are not usable with -trimpath.
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "THERMO_MODELS.md"))
	if err != nil {
		t.Fatalf("read thermo model docs: %v", err)
	}
	doc := string(data)
	for _, want := range []string{
		"PCR kinetics simulator",
		"nn-duplex-v1",
		"nn-structure-v1",
		"binding",
		"pcr",
		"gel",
		"owczarzy08",
		"IUPAC thermodynamics policy",
		"Modified probes are not fully modeled",
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("thermo docs missing %q", want)
		}
	}
}
