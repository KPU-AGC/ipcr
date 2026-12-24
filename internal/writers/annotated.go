// internal/writers/annotated.go
package writers

import (
	"io"
	"ipcr/internal/common"
	"ipcr/internal/jsonlutil"
	"ipcr/internal/output"
	"ipcr/internal/pretty"
	"ipcr/internal/probeoutput"
	"sort"
)

type annotatedArgs struct {
	Sort     bool
	Header   bool
	Pretty   bool
	Opt      pretty.Options
	FastaIDs string // --fasta-ids mode for FASTA record IDs ("" = experiment)
	In       <-chan probeoutput.AnnotatedProduct
}

func drainAnnotated(ch <-chan probeoutput.AnnotatedProduct) []probeoutput.AnnotatedProduct {
	list := make([]probeoutput.AnnotatedProduct, 0, 128)
	for ap := range ch {
		list = append(list, ap)
	}
	return list
}

func init() {
	// JSON array
	RegisterAnnotated(output.FormatJSON, func(w io.Writer, payload interface{}) error {
		args := payload.(annotatedArgs)
		list := drainAnnotated(args.In)
		if args.Sort {
			sort.SliceStable(list, func(i, j int) bool {
				return common.LessProduct(list[i].Product, list[j].Product)
			})
		}
		return probeoutput.WriteJSON(w, list)
	})

	// JSONL streaming unless --sort is requested; sorted JSONL is buffered.
	RegisterAnnotated(output.FormatJSONL, func(w io.Writer, payload interface{}) error {
		args := payload.(annotatedArgs)
		pipe, done := StartAnnotatedJSONLWriter(w, 64)
		if args.Sort {
			list := drainAnnotated(args.In)
			sort.SliceStable(list, func(i, j int) bool {
				return common.LessProduct(list[i].Product, list[j].Product)
			})
			for _, ap := range list {
				pipe <- ap
			}
			close(pipe)
			return <-done
		}
		return jsonlutil.Forward(args.In, pipe, done)
	})

	// FASTA (stream or buffered+sort)
	RegisterAnnotated(output.FormatFASTA, func(w io.Writer, payload interface{}) error {
		args := payload.(annotatedArgs)
		if args.Sort {
			list := drainAnnotated(args.In)
			sort.SliceStable(list, func(i, j int) bool {
				return common.LessProduct(list[i].Product, list[j].Product)
			})
			return probeoutput.WriteFASTAWithIDs(w, list, args.FastaIDs)
		}
		return probeoutput.StreamFASTAWithIDs(w, args.In, args.FastaIDs)
	})

	// TEXT/TSV (+ optional pretty blocks)
	RegisterAnnotated(output.FormatText, func(w io.Writer, payload interface{}) error {
		args := payload.(annotatedArgs)
		render := func(ap probeoutput.AnnotatedProduct) string {
			if !args.Pretty {
				return ""
			}
			return probeoutput.RenderPrettyWithOptions(ap, args.Opt)
		}

		if args.Sort {
			list := drainAnnotated(args.In)
			sort.SliceStable(list, func(i, j int) bool {
				return common.LessProduct(list[i].Product, list[j].Product)
			})
			return probeoutput.WriteTextWithRenderer(w, list, args.Header, render)
		}
		return probeoutput.StreamTextWithRenderer(w, args.In, args.Header, render)
	})
}

// Public API (unchanged)
func StartAnnotatedWriter(out io.Writer, format string, sort, header, prettyMode bool, bufSize int) (chan<- probeoutput.AnnotatedProduct, <-chan error) {
	return StartAnnotatedWriterWithPrettyOptions(out, format, sort, header, prettyMode, pretty.DefaultOptions, bufSize)
}

func StartAnnotatedWriterWithPrettyOptions(out io.Writer, format string, sort, header, prettyMode bool, popt pretty.Options, bufSize int) (chan<- probeoutput.AnnotatedProduct, <-chan error) {
	return StartAnnotatedWriterWithFastaIDs(out, format, sort, header, prettyMode, popt, "", bufSize)
}

// StartAnnotatedWriterWithFastaIDs is StartAnnotatedWriterWithPrettyOptions
// plus the --fasta-ids mode used for FASTA record IDs.
func StartAnnotatedWriterWithFastaIDs(out io.Writer, format string, sort, header, prettyMode bool, popt pretty.Options, fastaIDs string, bufSize int) (chan<- probeoutput.AnnotatedProduct, <-chan error) {
	if bufSize <= 0 {
		bufSize = 64
	}
	in := make(chan probeoutput.AnnotatedProduct, bufSize)
	errCh := make(chan error, 1)
	go func() {
		err := WriteAnnotated(format, out, annotatedArgs{
			Sort:     sort,
			Header:   header,
			Pretty:   prettyMode,
			Opt:      popt,
			FastaIDs: fastaIDs,
			In:       in,
		})
		errCh <- err
		for range in { // after an early error, keep senders from blocking
		}
	}()
	return in, errCh
}
