package thermocli

import (
	"flag"
	"fmt"
	"io"
	"ipcr-core/oligo"
	"ipcr-core/primer"
	"ipcr-core/thermo"
	"ipcr/internal/clibase"
	"ipcr/internal/cliutil"
	"ipcr/internal/thermomodel"
	"strings"
)

type sliceValue struct{ dst *[]string }

func (s *sliceValue) String() string {
	if s.dst == nil {
		return ""
	}
	return strings.Join(*s.dst, ",")
}
func (s *sliceValue) Set(v string) error { *s.dst = append(*s.dst, v); return nil }

type Options struct {
	clibase.Common

	// Thermo knobs
	AnnealTempC    float64
	NaSpec         string
	MgSpec         string
	DntpSpec       string
	PrimerConcSpec string
	SaltModel      string
	AllowIndel     bool

	// NEW: ssDNA mode (BS-PCR)
	SingleStranded bool

	// Model mode for staged thermodynamic implementations.
	ThermoModel string

	// Thermodynamic policy for degenerate/IUPAC primers in NN modes.
	IUPACThermoPolicy        string
	IUPACThermoMaxExpansions int

	// Denominator mode for ΔΔG→ΔTm conversion: "fixed" (D=200) or "auto".
	DenomMode string

	// Oligo input
	OligoInline []string
	OligosTSV   string

	// Probe
	Probe           string
	ProbeName       string
	ProbeMaxMM      int
	ProbeWeight     float64
	ProbeThermo     bool
	ProbeScoreMode  string
	ProbeMinMarginC float64

	// Ranking/output (NOTE: score is always included in ipcr-thermo)
	Rank          string
	ThermoDetails bool
	ScoreProfile  string

	// Thermo addons (thermo-only)
	ExtAlpha       float64
	LenKneeBP      int
	LenSteep       float64
	LenMaxPenC     float64
	StructHairpin  bool
	StructDimer    bool
	StructScale    float64
	BindWeight     float64
	ExtWeight      float64
	BandMassWeight float64
}

func NewFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	clibase.UsageCommon(fs, name, func(out io.Writer, _ func(string) string) {
		_, _ = fmt.Fprintln(out, "Usage:")
		_, _ = fmt.Fprintf(out, "  %s [options] --forward AAA --reverse TTT ref.fa[.gz]\n", name)
		_, _ = fmt.Fprintf(out, "  %s [options] --primers panel.tsv ref*.fa.gz\n", name)
		_, _ = fmt.Fprintf(out, "  %s [options] --oligo ID:SEQ --oligo ID2:SEQ ... ref.fa[.gz]\n", name)
		_, _ = fmt.Fprintf(out, "  %s [options] --oligos oligos.tsv ref*.fa.gz\n", name)

		_, _ = fmt.Fprintln(out, "\nOligo input:")
		_, _ = fmt.Fprintln(out, "      --oligo string         Oligo (ID:SEQ or SEQ). Repeatable.")
		_, _ = fmt.Fprintln(out, "      --oligos string        Oligo TSV (two columns: id seq)")

		_, _ = fmt.Fprintln(out, "\nThermo scoring:")
		_, _ = fmt.Fprintf(out, "      --anneal-temp float    Annealing temperature (°C) [%s]\n", "60")
		_, _ = fmt.Fprintf(out, "      --na string            Monovalent salt, e.g., 50mM [%s]\n", "50mM")
		_, _ = fmt.Fprintf(out, "      --mg string            Mg2+, e.g., 3mM [%s]\n", "3mM")
		_, _ = fmt.Fprintf(out, "      --dntp string          Total dNTP, e.g., 200uM [%s]\n", "0mM")
		_, _ = fmt.Fprintf(out, "      --primer-conc string   Primer concentration, e.g., 250nM [%s]\n", "250nM")
		_, _ = fmt.Fprintf(out, "      --salt-model string    Salt model: %s [%s]\n", thermo.KnownSaltModels(), thermo.DefaultSaltModel)
		_, _ = fmt.Fprintln(out, "      --allow-indel          Allow a single 1-nt gap (bulge) per primer [false]")
		_, _ = fmt.Fprintln(out, "      --single-stranded      Treat target as ssDNA (BS-PCR): tiny dangling-end bonus + target-hairpin penalty [false]")
		_, _ = fmt.Fprintf(out, "      --thermo-model string  Scoring model: %s [%s]\n", thermomodel.KnownList(), thermomodel.Default())
		_, _ = fmt.Fprintln(out, "      --iupac-thermo-policy string  Degenerate-primer NN policy: matched | worst | best | mean | enumerate | strict [matched]")
		_, _ = fmt.Fprintln(out, "      --iupac-thermo-max-expansions int  Max concrete primer-pair expansions [256]")
		_, _ = fmt.Fprintf(out, "      --denom string         ΔΔG→ΔTm denominator: fixed | auto [%s]\n", "fixed")

		_, _ = fmt.Fprintln(out, "\nProbe (optional):")
		_, _ = fmt.Fprintf(out, "      --probe string         Internal probe (5'→3') [%s]\n", "")
		_, _ = fmt.Fprintf(out, "      --probe-name string    Probe label [%s]\n", "probe")
		_, _ = fmt.Fprintf(out, "      --probe-max-mm int     Max probe mismatches allowed [%s]\n", "0")
		_, _ = fmt.Fprintln(out, "      --probe-thermo         Score internal probe thermodynamics when --probe is supplied [true]")
		_, _ = fmt.Fprintln(out, "      --probe-score-mode string  Probe thermo mode: annotate | gate | blend [gate]")
		_, _ = fmt.Fprintf(out, "      --probe-min-margin float Minimum probe annealing margin for gate mode (°C) [%s]\n", "0")
		_, _ = fmt.Fprintf(out, "      --probe-weight float   Blend [0..1]: (1=min of margins) [%s]\n", "1.0")

		_, _ = fmt.Fprintln(out, "\nThermo extensions (scoring only; thermo binary):")
		_, _ = fmt.Fprintf(out, "      --score-profile string Score profile: binding | pcr | gel [%s]\n", "binding")
		_, _ = fmt.Fprintf(out, "      --ext-alpha float      Slope for extension prob vs margin [%s]\n", "0.45")
		_, _ = fmt.Fprintf(out, "      --length-knee-bp int   Soft-knee start (bp) for length bias [%s]\n", "550")
		_, _ = fmt.Fprintf(out, "      --length-steep float   Soft-knee steepness [%s]\n", "0.003")
		_, _ = fmt.Fprintf(out, "      --length-max-pen float Max °C-equivalent length penalty [%s]\n", "10")
		_, _ = fmt.Fprintf(out, "      --band-mass-weight float Gel profile bonus per 2× amplicon mass [%s]\n", "15")
		_, _ = fmt.Fprintln(out, "      --struct-hairpin       Penalize hairpins [true]")
		_, _ = fmt.Fprintln(out, "      --struct-dimer         Penalize primer-dimers [true]")
		_, _ = fmt.Fprintf(out, "      --struct-scale float   Structural penalties scale [%s]\n", "1.0")
		_, _ = fmt.Fprintf(out, "      --bind-weight float    Reserved bind weight (logit occupancy) [%s]\n", "1.0")
		_, _ = fmt.Fprintf(out, "      --ext-weight float     Weight for extension logit term [%s]\n", "1.0")

		_, _ = fmt.Fprintln(out, "\nRanking & outputs (thermo):")
		_, _ = fmt.Fprintln(out, "      score field is always included in outputs (TSV/JSON/JSONL).")
		_, _ = fmt.Fprintf(out, "      --rank string          Order by: score | coord [%s]\n", "score")
		_, _ = fmt.Fprintln(out, "      --thermo-details       Add NN thermo component columns to text/TSV output [false]")
		_, _ = fmt.Fprintln(out, "      (default is score; pass --rank coord to keep coordinate order.)")
	})
	return fs
}

func PrintExamples(out io.Writer) {
	clibase.PrintExamples(out, "ipcr-thermo", func(w io.Writer) {
		_, _ = fmt.Fprintln(w, "in-silico PCR with thermodynamic considerations.")
		_, _ = fmt.Fprintln(w, "Realistically, agnostically, add oligos with --oligo.")
		_, _ = fmt.Fprintln(w, "\nExample:")
		_, _ = fmt.Fprintln(w, "  ipcr-thermo \\")
		_, _ = fmt.Fprintln(w, "    --oligo ATGTCTATAAGCACCACAATG        --oligo TCATTTCAATAATGATTCAAGC \\")
		_, _ = fmt.Fprintln(w, "    --oligo CATTCTGACCTTTAAGCCGGTCAATGAG --oligo CCAAAAAGCGAGACCTCAAACTTACTCAG \\")
		_, _ = fmt.Fprintln(w, "    --mismatches 3 --circular --anneal-temp 60 \\")
		_, _ = fmt.Fprintln(w, "    Salmonella-Enteritidis.fna.gz ")
	})
}

func ParseArgs(fs *flag.FlagSet, argv []string) (Options, error) {
	var o Options
	var help bool
	var showExamples bool

	noHeader := clibase.Register(fs, &o.Common)

	oligoFlag := &sliceValue{dst: &o.OligoInline}
	fs.Var(oligoFlag, "oligo", "oligo (ID:SEQ or SEQ); repeatable")
	fs.StringVar(&o.OligosTSV, "oligos", "", "oligo TSV with 2 cols: id seq")

	fs.Float64Var(&o.AnnealTempC, "anneal-temp", 60, "annealing temperature (°C)")
	fs.StringVar(&o.NaSpec, "na", "50mM", "monovalent salt (e.g., 50mM)")
	fs.StringVar(&o.MgSpec, "mg", "3mM", "Mg2+ (e.g., 3mM)")
	fs.StringVar(&o.DntpSpec, "dntp", "0mM", "total dNTP concentration (e.g., 200uM)")
	fs.StringVar(&o.PrimerConcSpec, "primer-conc", "250nM", "primer concentration (e.g., 250nM)")
	fs.StringVar(&o.SaltModel, "salt-model", thermo.DefaultSaltModel.String(), "salt model: "+thermo.KnownSaltModels())

	fs.BoolVar(&o.AllowIndel, "allow-indel", false, "allow a single 1-nt gap (bulge) per primer")
	fs.BoolVar(&o.SingleStranded, "single-stranded", false, "target is ssDNA (BS-PCR mode)")

	fs.StringVar(&o.ThermoModel, "thermo-model", thermomodel.Default().String(), "scoring model: "+thermomodel.KnownList())
	fs.StringVar(&o.IUPACThermoPolicy, "iupac-thermo-policy", thermo.IUPACThermoPolicyMatched, "degenerate-primer NN policy: matched | worst | best | mean | enumerate | strict")
	fs.IntVar(&o.IUPACThermoMaxExpansions, "iupac-thermo-max-expansions", 256, "max concrete primer-pair expansions")
	fs.StringVar(&o.DenomMode, "denom", "fixed", "ΔΔG→ΔTm denominator: fixed | auto")

	fs.StringVar(&o.Probe, "probe", "", "internal probe (5'→3') [optional]")
	fs.StringVar(&o.ProbeName, "probe-name", "probe", "probe label")
	fs.IntVar(&o.ProbeMaxMM, "probe-max-mm", 0, "max probe mismatches [0]")
	fs.BoolVar(&o.ProbeThermo, "probe-thermo", true, "score internal probe thermodynamics when --probe is supplied")
	fs.StringVar(&o.ProbeScoreMode, "probe-score-mode", "gate", "probe thermo mode: annotate | gate | blend")
	fs.Float64Var(&o.ProbeMinMarginC, "probe-min-margin", 0, "minimum probe annealing margin for gate mode (°C)")
	fs.Float64Var(&o.ProbeWeight, "probe-weight", 1.0, "blend [0..1]: 1 favors probe strongly")

	fs.StringVar(&o.Rank, "rank", "score", "order by: score | coord")
	fs.BoolVar(&o.ThermoDetails, "thermo-details", false, "add NN thermo component columns to text/TSV output")
	fs.BoolVar(&help, "h", false, "show this help [false]")
	fs.BoolVar(&showExamples, "examples", false, "show quickstart examples and exit [false]")

	// Thermo addons (with defaults)
	fs.StringVar(&o.ScoreProfile, "score-profile", "binding", "score profile: binding | pcr | gel")
	fs.Float64Var(&o.ExtAlpha, "ext-alpha", 0.45, "slope for extension prob vs margin")
	fs.IntVar(&o.LenKneeBP, "length-knee-bp", 550, "soft-knee start (bp)")
	fs.Float64Var(&o.LenSteep, "length-steep", 0.003, "soft-knee steepness")
	fs.Float64Var(&o.LenMaxPenC, "length-max-pen", 10, "max length penalty (°C)")
	fs.Float64Var(&o.BandMassWeight, "band-mass-weight", 15, "gel profile band-mass bonus per 2x amplicon length")
	fs.BoolVar(&o.StructHairpin, "struct-hairpin", true, "penalize hairpins")
	fs.BoolVar(&o.StructDimer, "struct-dimer", true, "penalize primer-dimers")
	fs.Float64Var(&o.StructScale, "struct-scale", 1.0, "scale for structural penalties")
	fs.Float64Var(&o.BindWeight, "bind-weight", 1.0, "bind weight (reserved)")
	fs.Float64Var(&o.ExtWeight, "ext-weight", 1.0, "extension weight")

	flagArgs, posArgs := cliutil.SplitFlagsAndPositionals(fs, argv)
	if err := fs.Parse(flagArgs); err != nil {
		return o, err
	}
	if o.Version {
		return o, nil
	}
	if showExamples {
		return o, clibase.ErrPrintedAndExitOK
	}
	if help {
		return o, flag.ErrHelp
	}

	// Manual finalize (thermo): positionals → seq files; allow oligo OR primers
	o.Header = !*noHeader
	if len(posArgs) > 0 {
		exp, err := cliutil.ExpandPositionals(posArgs)
		if err != nil {
			return o, err
		}
		o.SeqFiles = append(o.SeqFiles, exp...)
	}

	hasOligoMode := len(o.OligoInline) > 0 || o.OligosTSV != ""
	usingInlinePair := o.Fwd != "" || o.Rev != ""
	if usingInlinePair {
		if o.Fwd == "" || o.Rev == "" {
			return o, fmt.Errorf("--forward and --reverse must be supplied together")
		}
		fwd, err := primer.Validate(o.Fwd)
		if err != nil {
			return o, fmt.Errorf("--forward: %w", err)
		}
		rev, err := primer.Validate(o.Rev)
		if err != nil {
			return o, fmt.Errorf("--reverse: %w", err)
		}
		o.Fwd = fwd
		o.Rev = rev
	}
	hasPairMode := o.PrimerFile != "" || (o.Fwd != "" && o.Rev != "")
	if !hasOligoMode && !hasPairMode {
		return o, fmt.Errorf("provide --oligo/--oligos OR --primers/--forward+--reverse")
	}
	if len(o.SeqFiles) == 0 {
		return o, fmt.Errorf("at least one sequence file is required (positional or --sequences)")
	}
	if err := clibase.ValidateSettings(&o.Common); err != nil {
		return o, err
	}
	if o.ProbeMaxMM < 0 {
		return o, fmt.Errorf("--probe-max-mm must be ≥ 0")
	}
	if strings.TrimSpace(o.Probe) != "" {
		probeSeq, err := oligo.Validate(o.Probe)
		if err != nil {
			return o, fmt.Errorf("--probe: %w", err)
		}
		o.Probe = probeSeq
	}

	switch strings.ToLower(o.Rank) {
	case "coord", "score":
	default:
		return o, fmt.Errorf("--rank must be 'coord' or 'score'")
	}
	mode, err := thermomodel.Parse(o.ThermoModel)
	if err != nil {
		return o, err
	}
	o.ThermoModel = mode.String()
	if !mode.Implemented() {
		return o, fmt.Errorf("--thermo-model %q is reserved for staged rollout but is not implemented yet; use %q", mode, thermomodel.LegacyHeuristic)
	}

	modeSalt, err := thermo.ParseSaltModel(o.SaltModel)
	if err != nil {
		return o, err
	}
	o.SaltModel = modeSalt.String()

	policy, err := thermo.ParseIUPACThermoPolicy(o.IUPACThermoPolicy)
	if err != nil {
		return o, err
	}
	o.IUPACThermoPolicy = policy
	if o.IUPACThermoMaxExpansions < 1 {
		return o, fmt.Errorf("--iupac-thermo-max-expansions must be >= 1")
	}

	switch strings.ToLower(o.DenomMode) {
	case "fixed", "auto":
	default:
		return o, fmt.Errorf("--denom must be 'fixed' or 'auto'")
	}
	switch strings.ToLower(o.ScoreProfile) {
	case "binding", "pcr", "gel":
		o.ScoreProfile = strings.ToLower(o.ScoreProfile)
	default:
		return o, fmt.Errorf("--score-profile must be 'binding', 'pcr', or 'gel'")
	}
	if o.ExtAlpha < 0 {
		return o, fmt.Errorf("--ext-alpha must be >= 0")
	}
	if o.LenKneeBP < 0 {
		return o, fmt.Errorf("--length-knee-bp must be >= 0")
	}
	if o.LenSteep < 0 {
		return o, fmt.Errorf("--length-steep must be >= 0")
	}
	if o.LenMaxPenC < 0 {
		return o, fmt.Errorf("--length-max-pen must be >= 0")
	}
	if o.BandMassWeight < 0 {
		return o, fmt.Errorf("--band-mass-weight must be >= 0")
	}
	switch strings.ToLower(o.ProbeScoreMode) {
	case "annotate", "gate", "blend":
		o.ProbeScoreMode = strings.ToLower(o.ProbeScoreMode)
	default:
		return o, fmt.Errorf("--probe-score-mode must be 'annotate', 'gate', or 'blend'")
	}
	if o.ProbeMinMarginC < -100 || o.ProbeMinMarginC > 100 {
		return o, fmt.Errorf("--probe-min-margin must be within [-100,100]")
	}
	if o.ProbeWeight < 0 || o.ProbeWeight > 1 {
		return o, fmt.Errorf("--probe-weight must be in [0,1]")
	}
	return o, nil
}
