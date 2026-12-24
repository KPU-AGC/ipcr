// internal/appcore/core.go
package appcore

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"ipcr-core/engine"
	"ipcr-core/primer"
	"ipcr/internal/cmdutil"
	"ipcr/internal/pipeline"
	"ipcr/internal/runutil"
	"ipcr/internal/writers"
	"runtime"
)

type Options struct {
	SeqFiles []string

	MaxMM          int
	TerminalWindow int
	MinLen         int
	MaxLen         int
	HitCap         int
	SeedLength     int
	Circular       bool

	Threads   int
	ChunkSize int
	DedupeCap int // NEW

	Quiet           bool
	NoMatchExitCode int
}

type VisitorFunc[T any] func(engine.Product) (keep bool, out T, err error)

type WriterFactory[T any] interface {
	NeedSites() bool
	NeedSeq() bool
	Start(out io.Writer, bufSize int) (chan<- T, <-chan error)
}

func effectiveMaxProductLen(globalMaxLen int, pairs []primer.Pair) int {
	effective := globalMaxLen
	unbounded := false

	for _, p := range pairs {
		if p.MaxProduct > 0 {
			if p.MaxProduct > effective {
				effective = p.MaxProduct
			}
			continue
		}
		if globalMaxLen <= 0 {
			unbounded = true
		}
	}

	if unbounded {
		return 0
	}
	return effective
}

func Run[T any](
	parent context.Context,
	stdout, stderr io.Writer,
	o Options,
	pairs []primer.Pair,
	visit VisitorFunc[T],
	wf WriterFactory[T],
) int {
	outw := bufio.NewWriter(stdout)

	// longest primer
	maxPLen := 0
	for _, pr := range pairs {
		if l := len(pr.Forward); l > maxPLen {
			maxPLen = l
		}
		if l := len(pr.Reverse); l > maxPLen {
			maxPLen = l
		}
	}
	effectiveMaxLen := effectiveMaxProductLen(o.MaxLen, pairs)
	if effectiveMaxLen > 0 && effectiveMaxLen < maxPLen {
		_, _ = fmt.Fprintf(stderr, "error: effective maximum product length (%d) is smaller than the longest primer length (%d)\n", effectiveMaxLen, maxPLen)
		return 2
	}
	if o.MinLen > 0 && o.MaxLen > 0 && o.MinLen > o.MaxLen {
		_, _ = fmt.Fprintf(stderr, "error: --min-length (%d) exceeds --max-length (%d)\n", o.MinLen, o.MaxLen)
		return 2
	}

	chunkSize, overlap, warns := runutil.ValidateChunking(o.Circular, o.ChunkSize, effectiveMaxLen, maxPLen)
	for _, w := range warns {
		cmdutil.Warnf(stderr, o.Quiet, "%s", w)
	}

	thr := o.Threads
	if thr <= 0 {
		thr = runtime.NumCPU()
	}

	sim := engine.New(engine.Config{
		MaxMM:          o.MaxMM,
		TerminalWindow: o.TerminalWindow,
		MinLen:         o.MinLen,
		MaxLen:         o.MaxLen,
		HitCap:         o.HitCap,
		NeedSites:      wf.NeedSites(),
		SeedLen:        o.SeedLength,
		Circular:       o.Circular,
	})

	inCh, writeErr := wf.Start(outw, thr*4)

	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	// Stop scanning if output fails (closed pipe, full disk).
	writeDone := make(chan error, 1)
	go func() {
		err := <-writeErr
		if err != nil {
			cancel()
		}
		writeDone <- err
	}()

	total, perr := cmdutil.RunStream[T](
		ctx,
		pipeline.Config{
			Threads:   thr,
			ChunkSize: chunkSize,
			Overlap:   overlap,
			Circular:  o.Circular,
			NeedSeq:   wf.NeedSeq(),
			DedupCap:  o.DedupeCap, // NEW
		},
		o.SeqFiles,
		pairs,
		sim,
		visit,
		func(x T) error {
			select {
			case inCh <- x:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	)

	close(inCh)
	if sim.HitCapReached() {
		cmdutil.Warnf(stderr, o.Quiet, "--hit-cap %d was reached; some amplicons may be missing (raise it, or use 0 for no limit)", o.HitCap)
	}

	if werr := <-writeDone; writers.IsBrokenPipe(werr) {
		return 0
	} else if werr != nil {
		_, _ = fmt.Fprintln(stderr, werr)
		return 3
	}
	if e := outw.Flush(); writers.IsBrokenPipe(e) {
		return 0
	} else if e != nil {
		_, _ = fmt.Fprintln(stderr, e)
		return 3
	}

	if perr != nil {
		if errors.Is(perr, context.Canceled) {
			return 130
		}
		_, _ = fmt.Fprintln(stderr, perr)
		return 3
	}
	if total == 0 {
		if !o.Quiet {
			_, _ = fmt.Fprintln(stderr, "No amplicons found.")
		}
		return o.NoMatchExitCode
	}
	return 0
}
