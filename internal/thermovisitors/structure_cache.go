package thermovisitors

import "ipcr-core/thermo"

// maxCachedStructures bounds the cache for panels of highly degenerate primers.
const maxCachedStructures = 1 << 16

type structureKey struct {
	kind string
	a, b string
	cond thermo.Conditions
}

type structureEntry struct {
	result thermo.StructureResult
	ok     bool
	err    error
}

// WithStructureCache returns a copy that remembers primer hairpins and dimers.
// They depend on the primers and conditions only, not on the product, so without
// a cache every product repeats the same work. The copy is not safe for
// concurrent use.
func (v Score) WithStructureCache() Score {
	v.structures = make(map[structureKey]structureEntry)
	return v
}

// cachedStructure returns the best structure of the given kind for oligo a, or
// for a and b together when kind is a cross-dimer.
func (v Score) cachedStructure(kind, a, b string, cond thermo.Conditions) (thermo.StructureResult, bool, error) {
	key := structureKey{kind: kind, a: a, b: b, cond: cond}
	if e, hit := v.structures[key]; hit {
		return e.result, e.ok, e.err
	}
	var e structureEntry
	opts := thermo.DefaultStructureOptions(cond)
	switch kind {
	case thermo.StructureHairpin:
		e.result, e.ok, e.err = thermo.BestHairpinPartition(a, opts)
	case thermo.StructureSelfDimer:
		e.result, e.ok, e.err = thermo.BestSelfDimerPartition(a, opts)
	default:
		e.result, e.ok, e.err = thermo.BestCrossDimerPartition(a, b, opts)
	}
	if v.structures != nil && len(v.structures) < maxCachedStructures {
		v.structures[key] = e
	}
	return e.result, e.ok, e.err
}
