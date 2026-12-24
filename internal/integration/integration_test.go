package integration

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"ipcr-core/engine"
	"ipcr/internal/app"
	"ipcr/internal/output"
	"ipcr/pkg/api"
	"os"
	"sort"
	"strings"
	"testing"
)

func write(t *testing.T, fn, data string) string {
	t.Helper()
	if err := os.WriteFile(fn, []byte(data), 0o644); err != nil {
		t.Fatalf("write %s: %v", fn, err)
	}
	return fn
}

func TestEndToEnd(t *testing.T) {
	fa := write(t, "itest.fa", ">s\nACGTACGTACGT\n")
	defer func() { _ = os.Remove(fa) }()

	var out, errBuf bytes.Buffer
	code := app.Run([]string{
		"--forward", "ACG",
		"--reverse", "ACG",
		"--sequences", fa,
	}, &out, &errBuf)

	if code != 0 {
		t.Fatalf("run exit %d, err=%s", code, errBuf.String())
	}
	if out.Len() == 0 {
		t.Fatalf("expected text output")
	}
}

func TestParallelMatchesEqualSerial(t *testing.T) {
	fa := write(t, "par.fa", ">s\nACGTACGTACGT\n")
	defer func() { _ = os.Remove(fa) }()

	run := func(threads int) string {
		var out, errB bytes.Buffer
		code := app.Run([]string{
			"--forward", "ACG",
			"--reverse", "ACG",
			"--sequences", fa,
			"--threads", fmt.Sprint(threads),
			"--output", "json",
			"--sort",
		}, &out, &errB)
		if code != 0 {
			t.Fatalf("exit %d err %s", code, errB.String())
		}
		return out.String()
	}

	serial := run(1)
	parallel := run(4)

	if serial != parallel {
		t.Fatalf("parallel output differs from serial\nserial: %s\nparallel:%s", serial, parallel)
	}
}

// text vs TSV parity still uses engine.Product directly for the writer API
func TestTextVsTSVParity(t *testing.T) {
	list := []engine.Product{
		{SequenceID: "s:0-12", ExperimentID: "x", Start: 0, End: 12, Length: 12, Type: "forward", FwdMM: 0, RevMM: 1, FwdMismatchIdx: nil, RevMismatchIdx: []int{2}},
		{SequenceID: "s:0-12", ExperimentID: "x", Start: 4, End: 8, Length: 4, Type: "revcomp", FwdMM: 1, RevMM: 0, FwdMismatchIdx: []int{1}, RevMismatchIdx: nil},
	}

	var textB, tsvB bytes.Buffer

	ch := make(chan engine.Product, len(list))
	for _, p := range list {
		ch <- p
	}
	close(ch)
	if err := output.StreamText(&textB, ch, false, false); err != nil {
		t.Fatalf("stream text: %v", err)
	}

	if err := output.WriteTSV(&tsvB, list, false); err != nil {
		t.Fatalf("write tsv: %v", err)
	}

	if textB.String() != tsvB.String() {
		t.Fatalf("parity mismatch\ntext:\n%s\ntsv:\n%s", textB.String(), tsvB.String())
	}
}

// ---- helpers for JSON canonicalization ----

// canonicalizeJSON parses the JSON array of v1 products into sorted, unique signatures.
func canonicalizeJSON(js string) ([]string, error) {
	var prods []api.ProductV1
	if err := json.Unmarshal([]byte(js), &prods); err != nil {
		return nil, err
	}
	uniq := make(map[string]struct{}, len(prods))
	for _, p := range prods {
		sig := fmt.Sprintf("%s\t%s\t%d\t%d\t%d\t%s",
			p.SequenceID, p.ExperimentID, p.Start, p.End, p.Length, p.Type)
		uniq[sig] = struct{}{}
	}
	out := make([]string, 0, len(uniq))
	for k := range uniq {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, nil
}

func TestChunkingKeepsBoundaryHits(t *testing.T) {
	fa := write(t, "chunk.fa", ">s\nACGTACGTACGTACGTACGTACGTACGT\n")
	defer func() { _ = os.Remove(fa) }()

	runJSON := func(chunk int) string {
		var out, errB bytes.Buffer
		args := []string{
			"--forward", "ACGTAC",
			"--reverse", "ACGTAC",
			"--sequences", fa,
			"--output", "json",
			"--sort",
			"--max-length", "8",
		}
		if chunk > 0 {
			args = append(args, "--chunk-size", fmt.Sprint(chunk))
		}
		code := app.Run(args, &out, &errB)
		if code != 0 {
			t.Fatalf("exit %d err %s", code, errB.String())
		}
		return out.String()
	}

	noChunkJSON := runJSON(0)
	chunkedJSON := runJSON(16)

	nc, err := canonicalizeJSON(noChunkJSON)
	if err != nil {
		t.Fatalf("canonicalize no-chunk (json): %v", err)
	}
	ck, err := canonicalizeJSON(chunkedJSON)
	if err != nil {
		t.Fatalf("canonicalize chunked (json): %v", err)
	}

	if strings.Join(nc, "\n") != strings.Join(ck, "\n") {
		var rawNo, rawCh bytes.Buffer
		_ = app.Run([]string{
			"--forward", "ACGTAC", "--reverse", "ACGTAC",
			"--sequences", fa, "--output", "text", "--sort", "--no-header",
			"--max-length", "8",
		}, &rawNo, &bytes.Buffer{})
		_ = app.Run([]string{
			"--forward", "ACGTAC", "--reverse", "ACGTAC",
			"--sequences", fa, "--output", "text", "--sort", "--no-header",
			"--max-length", "8", "--chunk-size", "16",
		}, &rawCh, &bytes.Buffer{})

		t.Fatalf("chunked output differs from no-chunking\nno-chunk(norm):\n%s\nchunked(norm):\n%s\n\nno-chunk(text):\n%s\nchunked(text):\n%s",
			strings.Join(nc, "\n"), strings.Join(ck, "\n"),
			trimHead(rawNo.String()), trimHead(rawCh.String()))
	}
}

func trimHead(out string) string {
	var b strings.Builder
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" ||
			strings.HasPrefix(line, "sequence_id") ||
			strings.HasPrefix(line, "source_file") ||
			strings.HasPrefix(line, "FWD ") ||
			strings.HasPrefix(line, "REV ") {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func TestChunkedRawTextMatchesNonChunkedUnderSort(t *testing.T) {
	fa := write(t, "chunk_raw.fa", ">s\nACGTACGTACGTACGTACGTACGTACGT\n")
	defer func() { _ = os.Remove(fa) }()

	runText := func(chunk int) string {
		var out, errB bytes.Buffer
		args := []string{
			"--forward", "ACGTAC", "--reverse", "ACGTAC",
			"--sequences", fa,
			"--output", "text", "--sort", "--no-header",
			"--max-length", "8",
		}
		if chunk > 0 {
			args = append(args, "--chunk-size", fmt.Sprint(chunk))
		}
		code := app.Run(args, &out, &errB)
		if code != 0 {
			t.Fatalf("exit %d err %s", code, errB.String())
		}
		return out.String()
	}

	noChunk := runText(0)
	chunked := runText(16)
	if noChunk != chunked {
		t.Fatalf("raw chunked output differs from no-chunking\nno-chunk:\n%s\nchunked:\n%s", noChunk, chunked)
	}
}

// A multi-record FASTA run with --fasta-ids source must name every amplicon
// after the record it came from, numbering per record.
func TestFASTASourceIDsEndToEnd(t *testing.T) {
	// seqA holds two copies of the amplicon, seqB one. --max-length keeps the
	// two seqA copies from also bridging into one long product.
	const fwd, rev = "ACGTTGCAAGCTAGCTAGGA", "TTGACCGATCGGATCCATGC"
	amp := fwd + "TTTTT" + "GCATGGATCCGATCGGTCAA" // fwd + spacer + revcomp(rev)
	fa := write(t, t.TempDir()+"/multi.fa",
		">seqA description words\n"+"GGGGG"+amp+"GGGGG"+amp+"GGGGG\n"+
			">seqB\n"+"CCCCC"+amp+"CCCCC\n"+
			">seqC no hits\nACACACACACACACACACACACAC\n")

	var out, errB bytes.Buffer
	code := app.Run([]string{
		"--forward", fwd,
		"--reverse", rev,
		"--max-length", "60",
		"--output", "fasta", "--fasta-ids", "source", "--sort",
		fa,
	}, &out, &errB)
	if code != 0 {
		t.Fatalf("exit %d, err=%s", code, errB.String())
	}
	var ids []string
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(line, ">") {
			ids = append(ids, strings.Fields(line[1:])[0])
			if !strings.Contains(line, " experiment=manual ") || !strings.Contains(line, " sequence_id=seq") {
				t.Errorf("header missing attributes: %q", line)
			}
		}
	}
	want := []string{"seqA_amp1", "seqA_amp2", "seqB_amp1"}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("ids = %v, want %v\n%s", ids, want, out.String())
	}
}

// samtools faidx names extracted regions "chr1:1000-2000". That is the record's
// own name, not a chunk marker.
func TestRangeLikeSequenceIDsAreKept(t *testing.T) {
	fwd, site := "ACGTACGGTCAA", "GCATGGATCCGA"
	seq := strings.Repeat("T", 50) + fwd + "TTTTT" + site + strings.Repeat("T", 50)
	fa := write(t, "region.fa", ">chr1:1000-2000\n"+seq+"\n>chr1:1000-2000\n"+seq+"\n")
	defer func() { _ = os.Remove(fa) }()
	for _, chunk := range []string{"0", "60"} {
		var out, errB bytes.Buffer
		code := app.Run([]string{"--forward", fwd, "--reverse", "TCGGATCCATGC", "--output", "json", "--max-length", "40", "--chunk-size", chunk, fa}, &out, &errB)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, errB.String())
		}
		var got []api.ProductV1
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 { // one per record, even though the names repeat
			t.Fatalf("chunk %s: got %d products, want 2: %+v", chunk, len(got), got)
		}
		for _, p := range got {
			if p.SequenceID != "chr1:1000-2000" || p.Start != 50 || p.End != 79 {
				t.Fatalf("chunk %s: %+v", chunk, p)
			}
		}
	}
}
