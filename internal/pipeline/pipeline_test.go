package pipeline

import (
	"context"
	"ipcr-core/engine"
	"ipcr-core/primer"
	"os"
	"path/filepath"
	"testing"
)

func TestForEachProduct_NoChunking(t *testing.T) {
	// Make a tiny FASTA
	fn := "pipe_test.fa"
	defer func() { _ = os.Remove(fn) }()
	if err := os.WriteFile(fn, []byte(">s\nACGTACGTACGT\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	pairs := []primer.Pair{{
		ID: "x", Forward: "ACG", Reverse: "ACG", MinProduct: 0, MaxProduct: 1000,
	}}
	eng := engine.New(engine.Config{MaxLen: 1000})
	var n int
	err := ForEachProduct(context.Background(), Config{
		Threads: 1, ChunkSize: 0, Overlap: 0, Circular: false, NeedSeq: true,
	}, []string{fn}, pairs, eng, func(p engine.Product) error {
		n++
		return nil
	})
	if err != nil {
		t.Fatalf("pipeline err: %v", err)
	}
	if n == 0 {
		t.Fatal("expected at least one product")
	}
}

func TestForEachProduct_MissingFileKeepsOtherResults(t *testing.T) {
	dir := t.TempDir()
	names := []string{"a.fa", "missing1.fa", "b.fa", "missing2.fa", "c.fa"}
	files := make([]string, 0, len(names))
	for _, name := range names {
		fn := filepath.Join(dir, name)
		files = append(files, fn)
		if name[0] == 'm' {
			continue
		}
		if err := os.WriteFile(fn, []byte(">s\nACGTACAAAAGGTACC\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pairs := []primer.Pair{{ID: "x", Forward: "ACGTAC", Reverse: "GGTACC"}}
	for i := 0; i < 50; i++ {
		seen := map[string]bool{}
		err := ForEachProduct(context.Background(), Config{Threads: 4}, files, pairs,
			engine.New(engine.Config{MinLen: 16, MaxLen: 100}), func(p engine.Product) error {
				seen[p.SourceFile] = true
				return nil
			})
		if err == nil {
			t.Fatal("expected an error for the missing files")
		}
		if len(seen) != 3 {
			t.Fatalf("run %d: got results from %d files, want 3", i, len(seen))
		}
	}
}
