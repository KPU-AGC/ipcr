// core/engine/compiled.go
package engine

import "ipcr-core/primer"

// CompiledPanel contains panel-level state that is immutable after construction
// and shared read-only across sequence records, chunks and workers.
type CompiledPanel struct {
	Pairs []primer.Pair
	Cfg   Config

	sites  []primerSite
	siteOf [][sitesPerPair]uint32 // per pair, indexes into sites
	seeds  []*seedTable           // one per distinct seed length
	maxLen int                    // longest primer
}

// CompilePanel collects the distinct primer sites of a panel and builds their
// seed tables.
func (e *Engine) CompilePanel(pairs []primer.Pair) *CompiledPanel {
	cp := &CompiledPanel{
		Pairs:  append([]primer.Pair(nil), pairs...),
		Cfg:    e.cfg,
		siteOf: make([][sitesPerPair]uint32, len(pairs)),
		maxLen: maxPrimerLen(pairs),
	}
	tw := e.cfg.TerminalWindow
	if tw < 0 {
		tw = 0
	}

	type siteKey struct {
		seq string
		rc  bool
	}
	ids := make(map[siteKey]uint32, sitesPerPair*len(pairs))
	site := func(oligo string, rc bool) uint32 {
		key := siteKey{oligo, rc}
		id, ok := ids[key]
		if !ok {
			id = uint32(len(cp.sites))
			ids[key] = id
			if rc { // the primer's 3' end is on the left
				cp.sites = append(cp.sites, newPrimerSite(primer.RevComp([]byte(oligo)), tw, 0))
			} else {
				cp.sites = append(cp.sites, newPrimerSite([]byte(oligo), 0, tw))
			}
		}
		return id
	}
	for i, p := range cp.Pairs {
		cp.siteOf[i] = [sitesPerPair]uint32{
			siteFwdA: site(p.Forward, false),
			siteFwdB: site(p.Reverse, false),
			siteRevA: site(p.Forward, true),
			siteRevB: site(p.Reverse, true),
		}
	}
	cp.buildSeeds()
	return cp
}

func (cp *CompiledPanel) buildSeeds() {
	if cp.Cfg.SeedLen < 0 {
		return // seeding disabled
	}
	var words [maxSeedLen + 1][]seedWord
	for i := range cp.sites {
		s := &cp.sites[i]
		k := effectiveSeedLen(len(s.pat), cp.Cfg.SeedLen)
		if k == 0 {
			continue
		}
		s.seedLen = k
		s.seedOff = chooseSeedSpan(s.pat, k, s.left == 0)
		words[k], s.seeded = enumerateSeedWords(words[k], s, uint32(i), cp.Cfg.MaxMM, ApproxSeedMaxVariantsPerOrientation)
	}
	for k, w := range words {
		if len(w) > 0 {
			cp.seeds = append(cp.seeds, newSeedTable(k, w))
		}
	}
}

// SimulateCompiled scans one sequence using a precompiled primer panel. The
// compiled panel captures the Config used when it was built, keeping seed
// soundness and verification parameters aligned.
func (e *Engine) SimulateCompiled(seqID string, seq []byte, cp *CompiledPanel) []Product {
	return e.SimulateCompiledWithScratch(seqID, seq, cp, nil)
}

// SimulateCompiledWithScratch scans one sequence using a precompiled primer
// panel and caller-provided worker-local scratch buffers. The scratch value is
// reset before use and is not safe to share across goroutines.
func (e *Engine) SimulateCompiledWithScratch(seqID string, seq []byte, cp *CompiledPanel, scratch *SimulationScratch) []Product {
	var out []Product
	_ = e.ForEachCompiledProduct(seqID, seq, cp, scratch, func(p Product) error {
		out = append(out, p)
		return nil
	})
	return out
}

// ForEachCompiledProduct scans one sequence with a precompiled primer panel and
// calls emit for each product as it is joined. Unlike SimulateCompiled, it does
// not materialize a sequence-level []Product, which reduces peak memory for
// dense-hit chunks. The scratch value is worker-local and must not be shared
// concurrently.
func (e *Engine) ForEachCompiledProduct(seqID string, seq []byte, cp *CompiledPanel, scratch *SimulationScratch, emit func(Product) error) error {
	if cp == nil || len(cp.Pairs) == 0 || emit == nil {
		return nil
	}

	cfg := cp.Cfg
	run := e
	if e == nil || e.cfg != cfg {
		run = &Engine{cfg: cfg}
	}
	if scratch == nil {
		scratch = NewSimulationScratch(cp)
	} else {
		scratch.reset(len(cp.sites))
	}
	matches := scratch.matches
	hitCap := cfg.HitCap

	n := len(seq)
	scan := run.scanTemplate(seq, cp.maxLen)

	// Each site has one seed span, so this visits any start at most once per site,
	// in ascending order. Starts at n or later repeat earlier ones after the
	// circular extension.
	for _, table := range cp.seeds {
		table.scan(scan, func(wordStart int, ids []uint32) {
			for _, id := range ids {
				s := &cp.sites[id]
				start := wordStart - s.seedOff
				if start >= n || hitCap > 0 && len(matches[id]) >= hitCap {
					continue
				}
				if m, ok := s.verify(scan, start, cfg.MaxMM); ok {
					matches[id] = append(matches[id], m)
				}
			}
		})
	}

	// Seed words cannot span non-ACGT bytes, but such bytes are allowed as
	// mismatches, so check those starts directly.
	if cfg.MaxMM > 0 {
		cp.scanNonACGT(scan, n, matches)
	}

	// Sites without seeds: seeding disabled, or too many variants.
	for i := range cp.sites {
		if s := &cp.sites[i]; !s.seeded {
			matches[i] = run.fullScan(scan, n, s.pat, s.left, s.right)
		}
		if hitCap > 0 && e != nil && len(matches[i]) >= hitCap {
			e.hitCapReached.Store(true)
		}
	}

	for i, p := range cp.Pairs {
		of := &cp.siteOf[i]
		if err := run.forEachJoinedProduct(seqID, seq, p,
			matches[of[siteFwdA]], matches[of[siteFwdB]], matches[of[siteRevA]], matches[of[siteRevB]], emit); err != nil {
			return err
		}
	}
	return nil
}
