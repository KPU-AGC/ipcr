package engine

import "ipcr-core/primer"

const matchSliceShrinkCap = 16384

// SimulationScratch owns per-sequence buffers reused by one worker. It is not
// safe for concurrent use; the pipeline allocates one scratch value per worker.
type SimulationScratch struct {
	matches [][]primer.Match // per CompiledPanel site
}

// NewSimulationScratch creates reusable buffers sized for a compiled panel.
func NewSimulationScratch(cp *CompiledPanel) *SimulationScratch {
	s := &SimulationScratch{}
	if cp != nil {
		s.reset(len(cp.sites))
	}
	return s
}

// NewSimulationScratch creates reusable buffers for callers using Engine as the
// simulator implementation.
func (e *Engine) NewSimulationScratch(cp *CompiledPanel) *SimulationScratch {
	return NewSimulationScratch(cp)
}

func (s *SimulationScratch) reset(sites int) {
	if cap(s.matches) < sites {
		s.matches = make([][]primer.Match, sites)
		return
	}
	s.matches = s.matches[:sites]
	for i, m := range s.matches {
		if cap(m) > matchSliceShrinkCap {
			s.matches[i] = nil
		} else {
			s.matches[i] = m[:0]
		}
	}
}
