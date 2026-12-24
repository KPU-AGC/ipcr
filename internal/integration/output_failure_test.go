package integration

import (
	"bytes"
	"context"
	"errors"
	"io"
	"ipcr/internal/app"
	"ipcr/internal/multiplexapp"
	"ipcr/internal/nestedapp"
	"ipcr/internal/probeapp"
	"ipcr/internal/thermoapp"
	"os"
	"strings"
	"testing"
	"time"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

type runFunc func(context.Context, []string, io.Writer, io.Writer) int

func runWithTimeout(t *testing.T, name string, run runFunc, args []string, stdout io.Writer) (int, string) {
	t.Helper()
	var stderr bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- run(context.Background(), args, stdout, &stderr) }()
	select {
	case code := <-done:
		return code, stderr.String()
	case <-time.After(20 * time.Second):
		t.Fatalf("%s %v: hung", name, args)
		return 0, ""
	}
}

// A failed write must end the run with an error. It used to deadlock.
func TestOutputErrorsEndTheRun(t *testing.T) {
	rec := ">s\n" + "ACGTACGGTCAA" + strings.Repeat("T", 60) + "GCATGGATCCGA" + "\n"
	many := write(t, "many.fa", strings.Repeat(rec, 5000))
	one := write(t, "one.fa", rec)
	defer func() { _ = os.Remove(many); _ = os.Remove(one) }()

	primers := []string{"--forward", "ACGTACGGTCAA", "--reverse", "TCGGATCCATGC", "--self=false"}
	tools := []struct {
		name  string
		run   runFunc
		extra []string
	}{
		{"ipcr", app.RunContext, nil},
		{"ipcr-multiplex", multiplexapp.RunContext, nil},
		{"ipcr-probe", probeapp.RunContext, []string{"--probe", "TTTTTT"}},
		{"ipcr-nested", nestedapp.RunContext, []string{"--inner-forward", "ACGTACGGTCAA", "--inner-reverse", "TCGGATCCATGC"}},
		{"ipcr-thermo", thermoapp.RunContext, nil},
	}
	for _, tool := range tools {
		for _, format := range []string{"text", "json", "jsonl", "fasta"} {
			for _, fa := range []string{many, one} {
				args := append(append(append([]string{}, primers...), tool.extra...), "--output", format, fa)
				var stdout io.Writer = failingWriter{}
				want := 3
				if tool.name == "ipcr-nested" && format == "fasta" {
					want, stdout = 2, io.Discard // unsupported format; usage goes to stdout
				}
				if code, stderr := runWithTimeout(t, tool.name, tool.run, args, stdout); code != want {
					t.Errorf("%s -o %s %s: exit %d, want %d (stderr %q)", tool.name, format, fa, code, want, stderr)
				}
			}
		}
		for _, bad := range [][]string{{"--output", "bogus"}, {"--mismatches", "-1"}, {"--min-length", "-1"}, {"--max-length", "-1"}} {
			args := append(append(append([]string{}, primers...), tool.extra...), append(bad, one)...)
			if code, _ := runWithTimeout(t, tool.name, tool.run, args, io.Discard); code != 2 {
				t.Errorf("%s %v: exit %d, want 2", tool.name, bad, code)
			}
		}
	}
}
