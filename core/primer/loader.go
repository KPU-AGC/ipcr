// core/primer/loader.go
package primer

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func parseLength(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err == nil && n < 0 {
		err = fmt.Errorf("%d is negative", n)
	}
	return n, err
}

// isHeaderRow recognizes column names such as "id fwd rev" or "name
// forward_primer reverse_primer". None of these words is a valid primer.
func isHeaderRow(f []string) bool {
	fwd, rev := strings.ToLower(f[1]), strings.ToLower(f[2])
	return (strings.HasPrefix(fwd, "fwd") || strings.HasPrefix(fwd, "forward")) &&
		strings.HasPrefix(rev, "rev")
}

func LoadTSV(path string) ([]Pair, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = fh.Close() }()

	var list []Pair
	sc := bufio.NewScanner(fh)
	ln := 0
	first := true
	for sc.Scan() {
		ln++
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		f := strings.Fields(line)
		// Accept 3 (id fwd rev), 4 (… min), or 5 (… min max) fields.
		if len(f) < 3 || len(f) > 5 {
			return nil, fmt.Errorf("%s:%d bad field count", path, ln)
		}
		if first && isHeaderRow(f) {
			first = false
			continue
		}
		first = false
		fwd, err := Validate(f[1])
		if err != nil {
			return nil, fmt.Errorf("%s:%d forward primer: %v", path, ln, err)
		}
		rev, err := Validate(f[2])
		if err != nil {
			return nil, fmt.Errorf("%s:%d reverse primer: %v", path, ln, err)
		}
		p := Pair{
			ID:      f[0],
			Forward: fwd,
			Reverse: rev,
		}
		if len(f) >= 4 {
			if p.MinProduct, err = parseLength(f[3]); err != nil {
				return nil, fmt.Errorf("%s:%d bad min: %v", path, ln, err)
			}
		}
		if len(f) == 5 {
			if p.MaxProduct, err = parseLength(f[4]); err != nil {
				return nil, fmt.Errorf("%s:%d bad max: %v", path, ln, err)
			}
		}
		if p.MaxProduct > 0 && p.MinProduct > p.MaxProduct {
			return nil, fmt.Errorf("%s:%d min %d exceeds max %d", path, ln, p.MinProduct, p.MaxProduct)
		}
		list = append(list, p)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return list, nil
}
