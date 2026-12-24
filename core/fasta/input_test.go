package fasta

import (
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func readAll(t *testing.T, path string, chunkSize int) []Record {
	t.Helper()
	var got []Record
	if err := StreamChunksPathCtx(context.Background(), path, chunkSize, 2, func(r Record) error {
		got = append(got, r)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestInputVariants(t *testing.T) {
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	_, _ = w.Write([]byte(">s\nACGT\n"))
	_ = w.Close()

	for name, tc := range map[string]struct {
		data    string
		id, seq string
	}{
		"gzip without suffix": {gz.String(), "s", "ACGT"},
		"byte-order mark":     {"\xef\xbb\xbf>s\nACGT\n", "s", "ACGT"},
		"RNA":                 {">s\nACGUacgu\n", "s", "ACGTACGT"},
		"unnamed record":      {">\nACGT\n", "record_1", "ACGT"},
	} {
		fn := filepath.Join(t.TempDir(), "in")
		if err := os.WriteFile(fn, []byte(tc.data), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, chunkSize := range []int{0, 100} {
			got := readAll(t, fn, chunkSize)
			if len(got) != 1 || got[0].ID != tc.id || string(got[0].Seq) != tc.seq {
				t.Errorf("%s, chunk size %d: got %+v", name, chunkSize, got)
			}
		}
		// The same bytes on stdin.
		fh, err := os.Open(fn)
		if err != nil {
			t.Fatal(err)
		}
		old := os.Stdin
		os.Stdin = fh
		got := readAll(t, "-", 0)
		os.Stdin = old
		_ = fh.Close()
		if len(got) != 1 || string(got[0].Seq) != tc.seq {
			t.Errorf("%s on stdin: got %+v", name, got)
		}
	}
}
