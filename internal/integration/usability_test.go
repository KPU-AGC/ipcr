package integration

import (
	"bytes"
	"fmt"
	"ipcr/internal/app"
	"os"
	"strings"
	"testing"
)

func TestUsageErrorsAreShortAndLeaveStdoutEmpty(t *testing.T) {
	var out, errB bytes.Buffer
	if code := app.Run([]string{"--mismatch", "2", "x.fa"}, &out, &errB); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if out.Len() != 0 {
		t.Fatalf("stdout should be empty, got %q", out.String())
	}
	if e := errB.String(); !strings.Contains(e, "Did you mean --mismatches?") || strings.Count(e, "\n") > 3 {
		t.Fatalf("stderr = %q", e)
	}
}

func TestNonFASTAInputIsAnError(t *testing.T) {
	fn := write(t, "not_fasta.txt", "p1\tACGTACGT\tACGTACGT\n")
	defer func() { _ = os.Remove(fn) }()
	var out, errB bytes.Buffer
	code := app.Run([]string{"-f", "ACGTACGG", "-r", "TTGACCAA", fn}, &out, &errB)
	if code != 3 || !strings.Contains(errB.String(), "not a FASTA file") {
		t.Fatalf("exit %d, stderr %q", code, errB.String())
	}
}

// Output must not depend on thread timing, even without --sort.
func TestOutputOrderIsIndependentOfThreads(t *testing.T) {
	var fa strings.Builder
	for i := 0; i < 300; i++ {
		_, _ = fmt.Fprintf(&fa, ">s%d\n%sACGTACGGTCAA%sGCATGGATCCGA\n", i, strings.Repeat("T", i%50*40), strings.Repeat("T", 40))
	}
	fn := write(t, "order.fa", fa.String())
	defer func() { _ = os.Remove(fn) }()
	run := func(threads string) string {
		var out, errB bytes.Buffer
		if code := app.Run([]string{"-f", "ACGTACGGTCAA", "-r", "TCGGATCCATGC", "--max-length", "100", "--chunk-size", "300", "-t", threads, fn}, &out, &errB); code != 0 {
			t.Fatalf("exit %d: %s", code, errB.String())
		}
		return out.String()
	}
	want := run("1")
	if strings.Count(want, "\n") != 301 {
		t.Fatalf("got %d lines, want 301", strings.Count(want, "\n"))
	}
	for i := 0; i < 10; i++ {
		if got := run("8"); got != want {
			t.Fatal("output order changed with threads")
		}
	}
}
