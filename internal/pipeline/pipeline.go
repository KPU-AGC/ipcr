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

// Key uniquely identifies a product in reference-global coordinates to
// deduplicate cross-chunk duplicates.
type Key struct {
	Base, File string
	Record     int // record number within File; IDs may repeat
	Start, End int
	Type, Exp  string
}

// ForEachProduct ...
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

	type job struct {
		rec        fasta.Record
		sourceFile string
	}
	type result struct {
		product engine.Product
		record  int
	}
	jobs := make(chan job, cfg.Threads*2)
	results := make(chan result, cfg.Threads*2)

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

					sendProduct := func(p engine.Product) error {
						if cfg.NeedSeq {
							p.Seq = engine.ProductSequence(j.rec.Seq, p)
						}
						p.SourceFile = j.sourceFile
						// Report record coordinates so --chunk-size never shows in output.
						p.Start += j.rec.Offset
						p.End += j.rec.Offset
						select {
						case results <- result{p, j.rec.Index}:
							return nil
						case <-ctx.Done():
							return ctx.Err()
						}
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
		for r := range results {
			if cerr != nil {
				continue
			}
			p := r.product
			k := Key{Base: p.SequenceID, File: p.SourceFile, Record: r.record, Start: p.Start, End: p.End, Type: p.Type, Exp: p.ExperimentID}
			if seen.Add(k) { // already seen recently
				continue
			}
			if err := visit(p); err != nil {
				cerr = err
				cancel()
			}
		}
	}()

	// Feed work. An unreadable file is reported at the end but does not affect
	// results from the other files.
	var inputErrs []error
feed:
	for _, fa := range seqFiles {
		err := fasta.StreamChunksPathCtx(ctx, fa, cfg.ChunkSize, cfg.Overlap, func(rec fasta.Record) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case jobs <- job{rec: rec, sourceFile: fa}:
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
	close(results)
	cwg.Wait()

	if err := parent.Err(); err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	return errors.Join(inputErrs...)
}
