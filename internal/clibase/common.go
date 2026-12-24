// internal/clibase/common.go
package clibase

import (
	"errors"
	"flag"
	"fmt"
	"ipcr-core/primer"
	"ipcr/internal/cliutil"
	"ipcr/internal/output"
)

// Common holds CLI fields shared by ipcr/ipcr-probe/ipcr-nested/ipcr-multiplex.
type Common struct {
	// Input
	PrimerFile string
	Fwd        string
	Rev        string
	SeqFiles   []string

	// PCR
	Mismatches     int
	MinLen         int
	MaxLen         int
	HitCap         int
	TerminalWindow int
	Self           bool // allow single-oligo amplification (A×rc(A), B×rc(B))

	// Performance
	Threads    int
	ChunkSize  int
	SeedLength int
	Circular   bool
	DedupeCap  int // LRU window capacity for cross-chunk de-duplication (0=default)

	// Output
	Output          string // text|json|jsonl|fasta
	Products        bool
	Pretty          bool
	Sort            bool
	Header          bool
	NoMatchExitCode int
	FastaIDs        string // FASTA record-ID style: experiment | source

	// Misc
	Quiet   bool
	Version bool
}

// sliceValue is a flag.Value that appends string occurrences to a slice.
type sliceValue struct{ dst *[]string }

func (s *sliceValue) String() string {
	if s.dst == nil {
		return ""
	}
	return fmt.Sprint(*s.dst)
}
func (s *sliceValue) Set(v string) error { *s.dst = append(*s.dst, v); return nil }

// Register wires shared flags onto fs and returns a pointer to the “no-header” bool.
func Register(fs *flag.FlagSet, c *Common) *bool {
	// Inputs
	fs.StringVar(&c.PrimerFile, "primers", "", "TSV primer file")
	fs.StringVar(&c.Fwd, "forward", "", "forward primer (5'→3')")
	fs.StringVar(&c.Rev, "reverse", "", "reverse primer (5'→3')")
	fs.StringVar(&c.PrimerFile, "p", "", "alias of --primers")
	fs.StringVar(&c.Fwd, "f", "", "alias of --forward")
	fs.StringVar(&c.Rev, "r", "", "alias of --reverse")
	seqVal := &sliceValue{dst: &c.SeqFiles}
	fs.Var(seqVal, "sequences", "FASTA file(s) (repeatable) or '-'")
	fs.Var(seqVal, "s", "alias of --sequences")

	// PCR
	fs.IntVar(&c.Mismatches, "mismatches", 0, "max mismatches per primer [0]")
	fs.IntVar(&c.MinLen, "min-length", 0, "minimum product length [0]")
	fs.IntVar(&c.MaxLen, "max-length", 2000, "maximum product length [2000]")
	fs.IntVar(&c.HitCap, "hit-cap", 10000, "max matches stored per primer/window (0=unlimited) [10000]")
	// New semantics: default 3; N<1 disables the 3′ clamp.
	fs.IntVar(&c.TerminalWindow, "terminal-window", 3, "3' terminal window (N<1 disables) [3]")
	fs.BoolVar(&c.Self, "self", true, "allow single-oligo amplification (A×rc(A), B×rc(B)) [true]")
	fs.IntVar(&c.Mismatches, "m", 0, "alias of --mismatches")

	// Performance
	fs.IntVar(&c.Threads, "threads", 0, "worker threads (0=all CPUs) [0]")
	fs.IntVar(&c.ChunkSize, "chunk-size", 0, "split sequences into N-bp windows (0=auto, -1=off) [0]")
	fs.IntVar(&c.SeedLength, "seed-length", 12, "seed length for multi-pattern scan (0=auto) [12]")
	fs.IntVar(&c.Threads, "t", 0, "alias of --threads")
	fs.BoolVar(&c.Circular, "circular", false, "treat each FASTA record as circular [false]")
	fs.BoolVar(&c.Circular, "c", false, "alias of --circular")
	fs.IntVar(&c.DedupeCap, "dedupe-cap", 200000, "dedupe window capacity for cross-chunk uniqueness [200000]")

	// Output
	fs.StringVar(&c.Output, "output", "text", "output: text | json | jsonl | fasta [text]")
	fs.StringVar(&c.Output, "o", "text", "alias of --output")
	fs.BoolVar(&c.Products, "products", false, "emit product sequences [false]")
	fs.BoolVar(&c.Pretty, "pretty", false, "pretty ASCII alignment block (text) [false]")
	fs.BoolVar(&c.Sort, "sort", false, "sort outputs deterministically [false]")
	noHeader := false
	fs.BoolVar(&noHeader, "no-header", false, "suppress header line [false]")
	fs.StringVar(&c.FastaIDs, "fasta-ids", output.FastaIDsExperiment, "FASTA record IDs: experiment ({exp}_{N}) | source ({seq_id}_amp{N}) [experiment]")
	// Default is now 0 so “no matches” is not treated as an error unless requested.
	fs.IntVar(&c.NoMatchExitCode, "no-match-exit-code", 0, "exit code when no amplicons found [0]")

	// Misc
	fs.BoolVar(&c.Quiet, "quiet", false, "suppress non-essential warnings [false]")
	fs.BoolVar(&c.Quiet, "q", false, "alias of --quiet")
	fs.BoolVar(&c.Version, "v", false, "print version and exit [false]")
	fs.BoolVar(&c.Version, "version", false, "print version and exit [false]")

	return &noHeader
}

func AfterParse(fs *flag.FlagSet, c *Common, noHeader *bool, posArgs []string) error {
	c.Header = !*noHeader
	if len(posArgs) > 0 {
		exp, err := cliutil.ExpandPositionals(posArgs)
		if err != nil {
			return err
		}
		c.SeqFiles = append(c.SeqFiles, exp...)
	}
	return Validate(c)
}

func Validate(c *Common) error {
	usingFile := c.PrimerFile != ""
	usingInline := c.Fwd != "" || c.Rev != ""
	switch {
	case usingFile && usingInline:
		return errors.New("--primers conflicts with --forward/--reverse")
	case usingInline && (c.Fwd == "" || c.Rev == ""):
		return errors.New("--forward and --reverse must be supplied together")
	case !usingFile && !usingInline:
		return errors.New("provide --primers or --forward/--reverse")
	}
	if usingInline {
		fwd, err := primer.Validate(c.Fwd)
		if err != nil {
			return fmt.Errorf("--forward: %w", err)
		}
		rev, err := primer.Validate(c.Rev)
		if err != nil {
			return fmt.Errorf("--reverse: %w", err)
		}
		c.Fwd = fwd
		c.Rev = rev
	}
	if len(c.SeqFiles) == 0 {
		return errors.New("at least one sequence file is required")
	}
	return ValidateSettings(c)
}

// ValidateSettings checks the shared options that do not depend on how primers
// were supplied. Every CLI must call it, directly or through Validate.
func ValidateSettings(c *Common) error {
	if c.Mismatches < 0 {
		return errors.New("--mismatches must be ≥ 0")
	}
	if c.MinLen < 0 {
		return errors.New("--min-length must be ≥ 0")
	}
	if c.MaxLen < 0 {
		return errors.New("--max-length must be ≥ 0")
	}
	if c.Threads < 0 {
		return errors.New("--threads must be ≥ 0")
	}
	if c.ChunkSize < -1 {
		return errors.New("--chunk-size must be ≥ -1")
	}
	if c.HitCap < 0 {
		return errors.New("--hit-cap must be ≥ 0")
	}
	if c.DedupeCap < 0 {
		return errors.New("--dedupe-cap must be ≥ 0")
	}
	switch c.Output {
	case output.FormatText, output.FormatJSON, output.FormatJSONL, output.FormatFASTA:
	default:
		return fmt.Errorf("invalid --output %q", c.Output)
	}
	if !output.ValidFastaIDs(c.FastaIDs) {
		return fmt.Errorf("invalid --fasta-ids %q (want %s or %s)", c.FastaIDs, output.FastaIDsExperiment, output.FastaIDsSource)
	}
	if c.TerminalWindow < -1 {
		return errors.New("--terminal-window must be ≥ -1")
	}
	if c.NoMatchExitCode < 0 || c.NoMatchExitCode > 255 {
		return errors.New("--no-match-exit-code must be between 0 and 255")
	}
	return nil
}
