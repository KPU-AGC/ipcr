package writers

import (
	"io"
	"ipcr-core/engine"
	"ipcr/internal/common"
	"ipcr/internal/jsonlutil"
	"ipcr/internal/output"
	"ipcr/internal/pretty"
)

type productArgs struct {
	Sort          bool
	Header        bool
	Pretty        bool
	Opt           pretty.Options
	Scores        bool   // NEW: include 'score' in TSV
	RankByScore   bool   // NEW: prefer score sort over coord
	ThermoDetails bool   // append compact NN thermodynamic diagnostics in text/TSV
	FastaIDs      string // --fasta-ids mode for FASTA record IDs ("" = experiment)
	In            <-chan engine.Product
}

func drainProducts(ch <-chan engine.Product) []engine.Product {
	list := make([]engine.Product, 0, 128)
	for p := range ch {
		list = append(list, p)
	}
	return list
}

func init() {
	// JSON array
	RegisterProduct(output.FormatJSON, func(w io.Writer, payload interface{}) error {
		args := payload.(productArgs)
		list := drainProducts(args.In)
		// Sorting for JSON (if requested)
		if args.Sort {
			if args.RankByScore {
				common.SortProductsByScore(list)
			} else {
				common.SortProducts(list)
			}
		}
		return output.WriteJSON(w, list)
	})

	// JSONL streaming unless --sort is requested; sorted JSONL is buffered.
	RegisterProduct(output.FormatJSONL, func(w io.Writer, payload interface{}) error {
		args := payload.(productArgs)
		pipe, done := StartProductJSONLWriter(w, 64)
		if args.Sort {
			list := drainProducts(args.In)
			if args.RankByScore {
				common.SortProductsByScore(list)
			} else {
				common.SortProducts(list)
			}
			for _, p := range list {
				pipe <- p
			}
			close(pipe)
			return <-done
		}
		return jsonlutil.Forward(args.In, pipe, done)
	})

	// FASTA (stream or buffered+sort)
	RegisterProduct(output.FormatFASTA, func(w io.Writer, payload interface{}) error {
		args := payload.(productArgs)
		if args.Sort {
			list := drainProducts(args.In)
			if args.RankByScore {
				common.SortProductsByScore(list)
			} else {
				common.SortProducts(list)
			}
			return output.WriteFASTAWithIDs(w, list, args.FastaIDs)
		}
		return output.StreamFASTAWithIDs(w, args.In, args.FastaIDs)
	})

	// TEXT/TSV (+ optional pretty blocks + optional 'score' column)
	RegisterProduct(output.FormatText, func(w io.Writer, payload interface{}) error {
		args := payload.(productArgs)

		writeHeader := func() error {
			if !args.Header {
				return nil
			}
			h := output.TSVHeader // canonical base header
			if args.Scores {
				h += "\tscore" // <- assignOp fix (was: h = h + "\tscore")
			}
			if args.ThermoDetails {
				h += "\t" + output.ThermoDetailsTSVHeader
			}
			_, err := io.WriteString(w, h+"\n")
			return err
		}

		writeRow := func(p engine.Product) error {
			row := output.FormatBaseRowTSV(p)
			switch {
			case args.Scores && args.ThermoDetails:
				row = output.FormatRowTSVWithScoreAndThermoDetails(p)
			case args.Scores:
				row = output.FormatRowTSVWithScore(p)
			case args.ThermoDetails:
				row = output.FormatRowTSVWithThermoDetails(p)
			}
			if _, err := io.WriteString(w, row+"\n"); err != nil {
				return err
			}
			if args.Pretty {
				if _, err := io.WriteString(w, pretty.RenderProductWithOptions(p, args.Opt)); err != nil {
					return err
				}
			}
			return nil
		}

		if args.Sort {
			// buffer, sort, then emit header + rows
			list := drainProducts(args.In)
			if args.RankByScore {
				common.SortProductsByScore(list)
			} else {
				common.SortProducts(list)
			}
			if err := writeHeader(); err != nil {
				return err
			}
			for _, p := range list {
				if err := writeRow(p); err != nil {
					return err
				}
			}
			return nil
		}

		// streaming mode (no sort): write header, then rows as they arrive
		if err := writeHeader(); err != nil {
			return err
		}
		for p := range args.In {
			if err := writeRow(p); err != nil {
				return err
			}
		}
		return nil
	})
}

// Public API (updated to carry scores & rank-by-score)
func StartProductWriter(out io.Writer, format string, sort, header, prettyMode, includeScore, rankByScore bool, bufSize int) (chan<- engine.Product, <-chan error) {
	return StartProductWriterWithThermoDetails(out, format, sort, header, prettyMode, includeScore, rankByScore, false, bufSize)
}

func StartProductWriterWithThermoDetails(out io.Writer, format string, sort, header, prettyMode, includeScore, rankByScore, thermoDetails bool, bufSize int) (chan<- engine.Product, <-chan error) {
	return StartProductWriterWithPrettyOptionsAndThermoDetails(out, format, sort, header, prettyMode, includeScore, rankByScore, thermoDetails, pretty.DefaultOptions, bufSize)
}

func StartProductWriterWithPrettyOptions(out io.Writer, format string, sort, header, prettyMode, includeScore, rankByScore bool, popt pretty.Options, bufSize int) (chan<- engine.Product, <-chan error) {
	return StartProductWriterWithPrettyOptionsAndThermoDetails(out, format, sort, header, prettyMode, includeScore, rankByScore, false, popt, bufSize)
}

func StartProductWriterWithPrettyOptionsAndThermoDetails(out io.Writer, format string, sort, header, prettyMode, includeScore, rankByScore, thermoDetails bool, popt pretty.Options, bufSize int) (chan<- engine.Product, <-chan error) {
	return StartProductWriterWithConfig(out, ProductWriterConfig{
		Format:        format,
		Sort:          sort,
		Header:        header,
		Pretty:        prettyMode,
		PrettyOptions: popt,
		IncludeScore:  includeScore,
		RankByScore:   rankByScore,
		ThermoDetails: thermoDetails,
		BufSize:       bufSize,
	})
}

// ProductWriterConfig bundles every product-writer option. Prefer it over the
// positional Start* helpers when adding new options.
type ProductWriterConfig struct {
	Format        string
	Sort          bool
	Header        bool
	Pretty        bool
	PrettyOptions pretty.Options // callers normally pass pretty.DefaultOptions
	IncludeScore  bool
	RankByScore   bool
	ThermoDetails bool
	FastaIDs      string // output.FastaIDsExperiment (default) or output.FastaIDsSource
	BufSize       int
}

func StartProductWriterWithConfig(out io.Writer, cfg ProductWriterConfig) (chan<- engine.Product, <-chan error) {
	bufSize := cfg.BufSize
	if bufSize <= 0 {
		bufSize = 64
	}
	in := make(chan engine.Product, bufSize)
	errCh := make(chan error, 1)
	go func() {
		err := WriteProduct(cfg.Format, out, productArgs{
			Sort:          cfg.Sort,
			Header:        cfg.Header,
			Pretty:        cfg.Pretty,
			Opt:           cfg.PrettyOptions,
			Scores:        cfg.IncludeScore,
			RankByScore:   cfg.RankByScore,
			ThermoDetails: cfg.ThermoDetails,
			FastaIDs:      cfg.FastaIDs,
			In:            in,
		})
		errCh <- err
		for range in { // after an early error, keep senders from blocking
		}
	}()
	return in, errCh
}
