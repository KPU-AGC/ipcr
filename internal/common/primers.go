// internal/common/primers.go
package common

import (
	"ipcr-core/primer"
	"strings"
)

// AddSelfPairs appends per-row A:self and B:self pairs (Forward == Reverse).
// Sequences are uppercased; Min/Max product bounds fall back to engine/global cfg.
func AddSelfPairs(pairs []primer.Pair) []primer.Pair {
	out := make([]primer.Pair, 0, len(pairs)+2*len(pairs))
	out = append(out, pairs...)
	for _, p := range pairs {
		if p.Forward != "" {
			u := strings.ToUpper(p.Forward)
			out = append(out, primer.Pair{
				ID:         p.ID + "+A:self",
				Forward:    u,
				Reverse:    u,
				MinProduct: 0,
				MaxProduct: 0,
			})
		}
		if p.Reverse != "" {
			u := strings.ToUpper(p.Reverse)
			out = append(out, primer.Pair{
				ID:         p.ID + "+B:self",
				Forward:    u,
				Reverse:    u,
				MinProduct: 0,
				MaxProduct: 0,
			})
		}
	}
	return out
}

// AddSelfPairsUnique appends A:self/B:self ONCE per unique forward/reverse sequence
// across the whole set, preserving first-seen order. Original pairs are kept as-is.
func AddSelfPairsUnique(pairs []primer.Pair) []primer.Pair {
	out := make([]primer.Pair, 0, len(pairs)+2*len(pairs))
	out = append(out, pairs...)

	seenA := make(map[string]struct{}, len(pairs))
	seenB := make(map[string]struct{}, len(pairs))
	for _, p := range pairs {
		if f := strings.ToUpper(strings.TrimSpace(p.Forward)); f != "" {
			if _, ok := seenA[f]; !ok {
				seenA[f] = struct{}{}
				out = append(out, primer.Pair{
					ID:         p.ID + "+A:self",
					Forward:    f,
					Reverse:    f,
					MinProduct: 0,
					MaxProduct: 0,
				})
			}
		}
		if r := strings.ToUpper(strings.TrimSpace(p.Reverse)); r != "" {
			if _, ok := seenB[r]; !ok {
				seenB[r] = struct{}{}
				out = append(out, primer.Pair{
					ID:         p.ID + "+B:self",
					Forward:    r,
					Reverse:    r,
					MinProduct: 0,
					MaxProduct: 0,
				})
			}
		}
	}
	return out
}

// AddCrossPairs appends one pair for every two different primers that no input
// pair combines, because any two primers in one tube can amplify together. IDs
// name both primers, as in "a.F+b.R". A primer sequence used by several pairs
// counts once, under the first pair that has it. Length bounds are left unset, so
// the global ones apply rather than those of either assay.
//
// The engine tries both orientations of a pair, so each combination is listed
// once. Self pairs are not included.
func AddCrossPairs(pairs []primer.Pair) []primer.Pair {
	type oligo struct{ name, seq string }
	combo := func(a, b string) [2]string {
		if a > b {
			a, b = b, a
		}
		return [2]string{a, b}
	}

	var oligos []oligo
	seen := make(map[string]bool, 2*len(pairs))
	designed := make(map[[2]string]bool, len(pairs))
	add := func(name, seq string) {
		if !seen[seq] {
			seen[seq] = true
			oligos = append(oligos, oligo{name, seq})
		}
	}
	for _, p := range pairs {
		f, r := strings.ToUpper(p.Forward), strings.ToUpper(p.Reverse)
		designed[combo(f, r)] = true
		add(p.ID+".F", f)
		add(p.ID+".R", r)
	}

	out := append([]primer.Pair(nil), pairs...)
	for i, a := range oligos {
		for _, b := range oligos[i+1:] {
			if !designed[combo(a.seq, b.seq)] {
				out = append(out, primer.Pair{ID: a.name + "+" + b.name, Forward: a.seq, Reverse: b.seq})
			}
		}
	}
	return out
}
