// core/primer/loader_test.go
package primer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadTSV(t *testing.T) {
	tmp := "tmp_primers.tsv"
	if err := os.WriteFile(tmp, []byte("p1 ACG ACG 5 15\n#comment\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(tmp) }()

	ps, err := LoadTSV(tmp)
	if err != nil || len(ps) != 1 || ps[0].ID != "p1" || ps[0].MinProduct != 5 || ps[0].MaxProduct != 15 {
		t.Fatalf("LoadTSV failed: %+v %v", ps, err)
	}
}

func TestLoadTSV_MinOnly_4Fields_OK(t *testing.T) {
	tmp := "tmp_primers_min.tsv"
	if err := os.WriteFile(tmp, []byte("p2 TTA GGA 7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(tmp) }()

	ps, err := LoadTSV(tmp)
	if err != nil {
		t.Fatalf("LoadTSV 4-field should succeed, got err: %v", err)
	}
	if len(ps) != 1 {
		t.Fatalf("expected 1 row, got %d", len(ps))
	}
	if ps[0].ID != "p2" || ps[0].Forward != "TTA" || ps[0].Reverse != "GGA" {
		t.Fatalf("unexpected row: %+v", ps[0])
	}
	if ps[0].MinProduct != 7 || ps[0].MaxProduct != 0 {
		t.Fatalf("expected min=7 max=0, got min=%d max=%d", ps[0].MinProduct, ps[0].MaxProduct)
	}
}

func TestLoadTSVValidatesAndNormalizesPrimers(t *testing.T) {
	tmp := "tmp_primers_normalized.tsv"
	if err := os.WriteFile(tmp, []byte("p3 acg try 8 20\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(tmp) }()

	ps, err := LoadTSV(tmp)
	if err != nil {
		t.Fatalf("LoadTSV should accept lowercase IUPAC after normalization, got: %v", err)
	}
	if len(ps) != 1 || ps[0].Forward != "ACG" || ps[0].Reverse != "TRY" {
		t.Fatalf("expected normalized primer row, got %+v", ps)
	}
}

func TestLoadTSVRejectsInvalidPrimerBase(t *testing.T) {
	tmp := "tmp_primers_invalid.tsv"
	if err := os.WriteFile(tmp, []byte("p4 ACG AXT\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(tmp) }()

	if _, err := LoadTSV(tmp); err == nil {
		t.Fatal("expected invalid primer error")
	}
}

func TestLoadTSVRejectsBadLengths(t *testing.T) {
	for _, bounds := range []string{"100abc", "-5", "0 -5", "500 100"} {
		fn := filepath.Join(t.TempDir(), "p.tsv")
		if err := os.WriteFile(fn, []byte("a ACGT ACGT "+bounds+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadTSV(fn); err == nil {
			t.Errorf("bounds %q: expected an error", bounds)
		}
	}
}

func TestLoadTSVSkipsHeaderRow(t *testing.T) {
	for _, header := range []string{"id\tfwd\trev\n", "# comment\nname\tForward_Primer\tReverse_Primer\tmin\tmax\n"} {
		fn := filepath.Join(t.TempDir(), "p.tsv")
		if err := os.WriteFile(fn, []byte(header+"a\tACGT\tTTGG\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := LoadTSV(fn)
		if err != nil || len(got) != 1 || got[0].ID != "a" {
			t.Fatalf("header %q: got %+v, err %v", header, got, err)
		}
	}
}
