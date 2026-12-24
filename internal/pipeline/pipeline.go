// internal/pipeline/pipeline.go
package pipeline

import (
	"context"
	"errors"
	"ipcr-core/engine"
	"ipcr-core/fasta"
	"ipcr-core/primer"
	"ipcr/internal/runutil"
	"sync"
)

// Config controls the scanning pipeline.
type Config struct {
	Threads   int  // number of worker goroutines (>=1)
	ChunkSize int  // FASTA chunking window; 0 disables chunking
	Overlap   int  // overlap between chunks (typically >= MaxLen or primerLen-1)
	Circular  bool // treat sequences as circular
	NeedSeq   bool // fill Product.Seq by slicing record sequence
	DedupCap  int  // NEW: capacity for LRU de-dup window (0=default)
}

// Products are handed over in batches. A worker that is ahead of the output
// order can buffer resultBatch*resultBuffer products before it waits.
const (
	resultBatch  = 64
	resultBuffer = 64
)

// Key uniquely identifies a product in reference-global coordinates to
// deduplicate cross-chunk duplicates.
type Key struct {
	Base, File string
	Record     int // record number within File; IDs may repeat
	Start, End int
	Type, Exp  string
}

// ForEachProduct scans every file and calls visit once per product, from a single
// goroutine and in input order whatever the number of threads.
func ForEachProduct(
	ctx context.Context,
	cfg Config,
	seqFiles []string,
	pairs []primer.Pair,
	sim Simulator,
	visit func(engine.Product) error,
) error {
	if cfg.Threads < 1 {
		cfg.Threads = 1
	}
	// Stop scanning as soon as the consumer fails.
	parent := ctx
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	type result struct {
		product engine.Product
		record  int
	}
	type job struct {
		rec        fasta.Record
		sourceFile string
		out        chan<- []result
	}
	// Each job has its own output channel, and order lists those channels in input
	// order. Reading them in turn makes output independent of thread timing.
	jobs := make(chan job, cfg.Threads)
	order := make(chan (<-chan []result), 2*cfg.Threads)

	compiledSim, useCompiled := sim.(CompiledSimulator)
	scratchCompiledSim, useScratchCompiled := sim.(ScratchCompiledSimulator)
	streamingSim, useStreaming := sim.(StreamingCompiledSimulator)
	var compiledPanel *engine.CompiledPanel
	if useCompiled {
		compiledPanel = compiledSim.CompilePanel(pairs)
	}

	// Workers
	var wg sync.WaitGroup
	wg.Add(cfg.Threads)
	for w := 0; w < cfg.Threads; w++ {
		go func() {
			defer wg.Done()
			var scratch *engine.SimulationScratch
			if useScratchCompiled {
				scratch = scratchCompiledSim.NewSimulationScratch(compiledPanel)
			}

			for {
				select {
				case <-ctx.Done():
					return
				case j, ok := <-jobs:
					if !ok {
						return
					}

					var batch []result
					flush := func() error {
						if len(batch) == 0 {
							return nil
						}
						select {
						case j.out <- batch:
							batch = nil
							return nil
						case <-ctx.Done():
							return ctx.Err()
						}
					}
					sendProduct := func(p engine.Product) error {
						if cfg.NeedSeq {
							p.Seq = engine.ProductSequence(j.rec.Seq, p)
						}
						p.SourceFile = j.sourceFile
						// Report record coordinates so --chunk-size never shows in output.
						p.Start += j.rec.Offset
						p.End += j.rec.Offset
						batch = append(batch, result{p, j.rec.Index})
						if len(batch) < resultBatch {
							return nil
						}
						return flush()
					}

					switch {
					case useStreaming:
						if err := streamingSim.ForEachCompiledProduct(j.rec.ID, j.rec.Seq, compiledPanel, scratch, sendProduct); err != nil {
							return
						}
					case useScratchCompiled:
						for _, p := range scratchCompiledSim.SimulateCompiledWithScratch(j.rec.ID, j.rec.Seq, compiledPanel, scratch) {
							if err := sendProduct(p); err != nil {
								return
							}
						}
					case useCompiled:
						for _, p := range compiledSim.SimulateCompiled(j.rec.ID, j.rec.Seq, compiledPanel) {
							if err := sendProduct(p); err != nil {
								return
							}
						}
					default:
						for _, p := range sim.SimulateBatch(j.rec.ID, j.rec.Seq, pairs) {
							if err := sendProduct(p); err != nil {
								return
							}
						}
					}
					if err := flush(); err != nil {
						return
					}
					close(j.out)
				}
			}
		}()
	}

	// Collector + bounded deduper (LRU)
	var (
		cerr error // owned by the collector until cwg.Wait returns
		cwg  sync.WaitGroup
		seen = runutil.NewLRUSet[Key](cfg.DedupCap) // NEW (defaulting inside NewLRUSet if <=0)
	)
	cwg.Add(1)
	go func() {
		defer cwg.Done()
		collect := func(r result) error {
			p := r.product
			k := Key{Base: p.SequenceID, File: p.SourceFile, Record: r.record, Start: p.Start, End: p.End, Type: p.Type, Exp: p.ExperimentID}
			if seen.Add(k) { // already seen recently
				return nil
			}
			return visit(p)
		}
		for out := range order {
			for {
				// A canceled worker may leave its channel open.
				var batch []result
				var ok bool
				select {
				case batch, ok = <-out:
				case <-ctx.Done():
					return
				}
				if !ok {
					break
				}
				for _, r := range batch {
					if err := collect(r); err != nil {
						cerr = err
						cancel()
						return
					}
				}
			}
		}
	}()

	// Feed work. An unreadable file is reported at the end but does not affect
	// results from the other files.
	var inputErrs []error
feed:
	for _, fa := range seqFiles {
		err := fasta.StreamChunksPathCtx(ctx, fa, cfg.ChunkSize, cfg.Overlap, func(rec fasta.Record) error {
			out := make(chan []result, resultBuffer)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case order <- out:
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case jobs <- job{rec: rec, sourceFile: fa, out: out}:
				return nil
			}
		})
		if err != nil {
			if ctx.Err() != nil {
				break feed
			}
			inputErrs = append(inputErrs, err)
		}
	}

	close(jobs)
	wg.Wait()
	close(order)
	cwg.Wait()

	if err := parent.Err(); err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	return errors.Join(inputErrs...)
}
