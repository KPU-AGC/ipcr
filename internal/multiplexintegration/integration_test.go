package multiplexintegration

import (
	"bytes"
	"encoding/json"
	"ipcr/internal/multiplexapp"
	"ipcr/pkg/api"
	"os"
	"sort"
	"strings"
	"testing"
)

func write(t *testing.T, name, data string) string {
	t.Helper()
	if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return name
}

func TestMultiplexJSON_EndToEnd(t *testing.T) {
	fa := write(t, "mplex.fa", ">s\nACGTACGTACGT\n")
	defer func() { _ = os.Remove(fa) }()

	// Two trivial pairs in TSV
	tsv := write(t, "pairs.tsv", "p1 ACG ACG\np2 CGT CGT\n")
	defer func() { _ = os.Remove(tsv) }()

	var out, errB bytes.Buffer
	code := multiplexapp.Run([]string{
		"--primers", tsv,
		"--sequences", fa,
		"--output", "json",
		"--sort",
	}, &out, &errB)

	if code != 0 {
		t.Fatalf("exit %d err=%s", code, errB.String())
	}
	if out.Len() == 0 {
		t.Fatalf("expected JSON output")
	}
}

func TestCrossPairsReportsProductsBetweenRows(t *testing.T) {
	const (
		aF, aR = "AGCTTGACCATGG", "GGATCCTTAGCAG"
		bF, bR = "TTGCACGGATACC", "CAGTCGGATTCAA"
	)
	rc := func(s string) string {
		b := []byte(s)
		for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
			b[i], b[j] = b[j], b[i]
		}
		return strings.NewReplacer("A", "T", "T", "A", "C", "G", "G", "C").Replace(string(b))
	}
	gap := strings.Repeat("T", 40)
	far := strings.Repeat("T", 500)
	fa := write(t, "cross.fa", ">s\n"+
		aF+gap+rc(aR)+far+ // designed a
		aF+gap+rc(bR)+far+ // a.F with b.R
		bF+gap+rc(aF)+far+ // two forward primers
		aR+gap+rc(bR)+"\n") // two reverse primers
	defer func() { _ = os.Remove(fa) }()
	// Row c repeats a.F, so a.F+c.R is a designed pair, not a cross pair.
	tsv := write(t, "cross.tsv", "a "+aF+" "+aR+"\nb "+bF+" "+bR+"\nc "+aF+" "+bR+"\n")
	defer func() { _ = os.Remove(tsv) }()

	run := func(extra ...string) string {
		var out, errB bytes.Buffer
		args := append([]string{"--primers", tsv, "--max-length", "200", "--output", "json", fa}, extra...)
		if code := multiplexapp.Run(args, &out, &errB); code != 0 {
			t.Fatalf("exit %d: %s", code, errB.String())
		}
		var got []api.ProductV1
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		ids := make([]string, 0, len(got))
		for _, p := range got {
			ids = append(ids, p.ExperimentID)
		}
		sort.Strings(ids)
		return strings.Join(ids, " ")
	}
	if got, want := run(), "a c"; got != want {
		t.Fatalf("default: got %q, want %q", got, want)
	}
	if got, want := run("--cross-pairs"), "a a.F+b.F a.R+b.R c"; got != want {
		t.Fatalf("--cross-pairs: got %q, want %q", got, want)
	}
}

func TestCrossPairsNeedsPrimerFile(t *testing.T) {
	var out, errB bytes.Buffer
	if code := multiplexapp.Run([]string{"--cross-pairs", "-f", "ACGTACGG", "-r", "TTGACCAA", "x.fa"}, &out, &errB); code != 2 {
		t.Fatalf("exit %d, want 2: %s", code, errB.String())
	}
}
