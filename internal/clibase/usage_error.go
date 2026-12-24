package clibase

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

// PrintUsageError reports invalid arguments without printing the full help, which
// would push the message off the screen and into redirected output.
func PrintUsageError(stderr io.Writer, fs *flag.FlagSet, err error) {
	_, _ = fmt.Fprintf(stderr, "error: %v\n", err)
	const undefined = "flag provided but not defined: -"
	if name, ok := strings.CutPrefix(err.Error(), undefined); ok {
		if s := closestFlag(fs, strings.TrimLeft(name, "-")); s != "" {
			_, _ = fmt.Fprintf(stderr, "Did you mean --%s?\n", s)
		}
	}
	_, _ = fmt.Fprintf(stderr, "Run '%s --help' for usage.\n", fs.Name())
}

// closestFlag returns the long flag nearest to name, or "" if none is close.
func closestFlag(fs *flag.FlagSet, name string) string {
	best, bestDist := "", 3
	fs.VisitAll(func(f *flag.Flag) {
		if len(f.Name) < 3 || len(name) < 3 {
			return
		}
		d := editDistance(name, f.Name)
		if strings.HasPrefix(f.Name, name) {
			d = 1
		}
		if d < bestDist {
			best, bestDist = f.Name, d
		}
	})
	return best
}

func editDistance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diag := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			diag, row[j] = row[j], min(row[j]+1, row[j-1]+1, diag+cost)
		}
	}
	return row[len(b)]
}
