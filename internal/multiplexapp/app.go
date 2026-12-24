// internal/multiplexapp/app.go
package multiplexapp

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"ipcr-core/engine"
	"ipcr-core/primer"
	"ipcr/internal/appcore"
	"ipcr/internal/cli"
	"ipcr/internal/clibase"
	"ipcr/internal/common"
	"ipcr/internal/runutil"
	"ipcr/internal/version"
	"ipcr/internal/visitors"
	"ipcr/internal/writers"
	"strings"
)

// collectPools scans argv to capture *all* occurrences of --forward/-f and --reverse/-r.
func collectPools(argv []string) (fwds, revs []string) {
	nextVal := func(i int) (string, int) {
		s := argv[i]
		if s == "" || s[0] == '-' {
			return "", i
		}
		return s, i + 1
	}
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		switch {
		case strings.HasPrefix(arg, "--forward="):
			fwds = append(fwds, strings.TrimPrefix(arg, "--forward="))
		case arg == "--forward":
			if val, j := nextVal(i + 1); val != "" {
				fwds, i = append(fwds, val), j-1
			}
		case strings.HasPrefix(arg, "-f="):
			fwds = append(fwds, strings.TrimPrefix(arg, "-f="))
		case arg == "-f":
			if val, j := nextVal(i + 1); val != "" {
				fwds, i = append(fwds, val), j-1
			}

		case strings.HasPrefix(arg, "--reverse="):
			revs = append(revs, strings.TrimPrefix(arg, "--reverse="))
		case arg == "--reverse":
			if val, j := nextVal(i + 1); val != "" {
				revs, i = append(revs, val), j-1
			}
		case strings.HasPrefix(arg, "-r="):
			revs = append(revs, strings.TrimPrefix(arg, "-r="))
		case arg == "-r":
			if val, j := nextVal(i + 1); val != "" {
				revs, i = append(revs, val), j-1
			}
		}
	}
	// Normalize/unique using the shared helper.
	return common.UniqueUpper(fwds), common.UniqueUpper(revs)
}

func validatePrimerPool(flagName string, seqs []string) ([]string, error) {
	seen := make(map[string]struct{}, len(seqs))
	out := make([]string, 0, len(seqs))
	for i, seq := range seqs {
		norm, err := primer.Validate(seq)
		if err != nil {
			return nil, fmt.Errorf("%s value %d: %w", flagName, i+1, err)
		}
		if _, ok := seen[norm]; ok {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out, nil
}

func expandPairsFromPools(fwds, revs []string, minLen, maxLen int) []primer.Pair {
	out := make([]primer.Pair, 0, len(fwds)*len(revs))
	for i, f := range fwds {
		for j, r := range revs {
			out = append(out, primer.Pair{
				ID:         fmt.Sprintf("F%d+R%d", i+1, j+1),
				Forward:    f,
				Reverse:    r,
				MinProduct: minLen,
				MaxProduct: maxLen,
			})
		}
	}
	return out
}

// self across pools: include every F×F and R×R combination (diagonal + cross)
// once when --self=true. The engine tries both orientations of a pair, so F2+F1
// would only repeat F1+F2.
func expandSelfAcrossPools(fwds, revs []string) []primer.Pair {
	out := make([]primer.Pair, 0, (len(fwds)*(len(fwds)+1)+len(revs)*(len(revs)+1))/2)
	for i, f1 := range fwds {
		for j, f2 := range fwds[i:] {
			out = append(out, primer.Pair{
				ID:      fmt.Sprintf("F%d+F%d:self", i+1, i+j+1),
				Forward: f1,
				Reverse: f2,
			})
		}
	}
	for i, r1 := range revs {
		for j, r2 := range revs[i:] {
			out = append(out, primer.Pair{
				ID:      fmt.Sprintf("R%d+R%d:self", i+1, i+j+1),
				Forward: r1,
				Reverse: r2,
			})
		}
	}
	return out
}

func RunContext(parent context.Context, argv []string, stdout, stderr io.Writer) int {
	outw := bufio.NewWriter(stdout)
	defer func() { _ = outw.Flush() }()

	fs := cli.NewFlagSet("ipcr-multiplex")
	fs.SetOutput(io.Discard)
	crossPairs := fs.Bool("cross-pairs", false, "also test primers from different --primers rows against each other")

	// No args → help
	if len(argv) == 0 {
		_, _ = cli.ParseArgs(fs, []string{"-h"})
		fs.SetOutput(outw)
		fs.Usage()
		if err := outw.Flush(); writers.IsBrokenPipe(err) {
			return 0
		} else if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 3
		}
		return 0
	}

	// Collect repeated inline primers before parsing (ParseArgs keeps only the last).
	fPool, rPool := collectPools(argv)

	opts, err := cli.ParseArgs(fs, argv)
	if err != nil {
		if errors.Is(err, clibase.ErrPrintedAndExitOK) {
			fs.SetOutput(outw)
			cli.PrintExamples(outw, "ipcr-multiplex")
			if e := outw.Flush(); writers.IsBrokenPipe(e) {
				return 0
			} else if e != nil {
				_, _ = fmt.Fprintln(stderr, e)
				return 3
			}
			return 0
		}
		if errors.Is(err, flag.ErrHelp) {
			fs.SetOutput(outw)
			fs.Usage()
			if e := outw.Flush(); writers.IsBrokenPipe(e) {
				return 0
			} else if e != nil {
				_, _ = fmt.Fprintln(stderr, e)
				return 3
			}
			return 0
		}
		clibase.PrintUsageError(stderr, fs, err)
		return 2
	}

	if opts.Version {
		version.Write(outw, "ipcr-multiplex")
		if e := outw.Flush(); writers.IsBrokenPipe(e) {
			return 0
		} else if e != nil {
			_, _ = fmt.Fprintln(stderr, e)
			return 3
		}
		return 0
	}

	if *crossPairs && opts.PrimerFile == "" {
		clibase.PrintUsageError(stderr, fs, errors.New("--cross-pairs needs --primers; repeated --forward/--reverse primers are already combined with each other"))
		return 2
	}

	var pairs []primer.Pair

	switch {
	case opts.PrimerFile != "":
		// TSV mode: keep row semantics; add A:self/B:self once per unique primer across file.
		var e error
		pairs, e = primer.LoadTSV(opts.PrimerFile)
		if e != nil {
			_, _ = fmt.Fprintln(stderr, e)
			return 2
		}
		designed := pairs
		if opts.Self {
			pairs = common.AddSelfPairsUnique(pairs)
		}
		if *crossPairs {
			pairs = append(pairs, common.AddCrossPairs(designed)[len(designed):]...)
		}

	default:
		// Inline mode.
		if len(fPool) == 0 && opts.Fwd != "" {
			fPool = []string{opts.Fwd}
		}
		if len(rPool) == 0 && opts.Rev != "" {
			rPool = []string{opts.Rev}
		}
		var e error
		fPool, e = validatePrimerPool("--forward", fPool)
		if e != nil {
			_, _ = fmt.Fprintln(stderr, e)
			return 2
		}
		rPool, e = validatePrimerPool("--reverse", rPool)
		if e != nil {
			_, _ = fmt.Fprintln(stderr, e)
			return 2
		}

		switch {
		case len(fPool) > 0 && len(rPool) > 0:
			pairs = append(pairs, expandPairsFromPools(fPool, rPool, opts.MinLen, opts.MaxLen)...)
			if opts.Self {
				pairs = append(pairs, expandSelfAcrossPools(fPool, rPool)...)
			}
		case len(fPool) > 0 && len(rPool) == 0:
			if !opts.Self {
				_, _ = fmt.Fprintln(stderr, "error: repeatable --forward was supplied without --reverse; enable single-oligo amplification with --self=true")
				return 2
			}
			pairs = append(pairs, expandSelfAcrossPools(fPool, nil)...)
		case len(rPool) > 0 && len(fPool) == 0:
			if !opts.Self {
				_, _ = fmt.Fprintln(stderr, "error: repeatable --reverse was supplied without --forward; enable single-oligo amplification with --self=true")
				return 2
			}
			pairs = append(pairs, expandSelfAcrossPools(nil, rPool)...)
		default:
			_, _ = fmt.Fprintln(stderr, "error: provide --forward/--reverse (repeatable) or --primers TSV")
			return 2
		}
	}

	termWin := runutil.EffectiveTerminalWindow(opts.TerminalWindow)
	coreOpts := appcore.Options{
		SeqFiles:        opts.SeqFiles,
		MaxMM:           opts.Mismatches,
		TerminalWindow:  termWin,
		MinLen:          opts.MinLen,
		MaxLen:          opts.MaxLen,
		HitCap:          opts.HitCap,
		SeedLength:      opts.SeedLength,
		Circular:        opts.Circular,
		Threads:         opts.Threads,
		ChunkSize:       opts.ChunkSize,
		DedupeCap:       opts.DedupeCap,
		Quiet:           opts.Quiet,
		NoMatchExitCode: opts.NoMatchExitCode,
	}
	vis := visitors.PassThrough{}
	wf := appcore.NewProductWriterFactory(opts.Output, opts.Sort, opts.Header, opts.Pretty, opts.Products, false, false)
	wf.FastaIDs = opts.FastaIDs
	return appcore.Run[engine.Product](parent, stdout, stderr, coreOpts, pairs, vis.Visit, wf)
}

func Run(argv []string, stdout, stderr io.Writer) int {
	return RunContext(context.Background(), argv, stdout, stderr)
}
