package multiplexapp

import (
	"strings"
	"testing"
)

func TestValidatePrimerPoolNormalizesAndDeduplicates(t *testing.T) {
	got, err := validatePrimerPool("--forward", []string{" acg ", "ACG", "try"})
	if err != nil {
		t.Fatalf("validatePrimerPool returned error: %v", err)
	}
	want := []string{"ACG", "TRY"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestValidatePrimerPoolRejectsInvalidBase(t *testing.T) {
	if _, err := validatePrimerPool("--reverse", []string{"ACGX"}); err == nil {
		t.Fatal("expected invalid primer error")
	}
}

func TestExpandSelfAcrossPoolsListsEachCombinationOnce(t *testing.T) {
	pairs := expandSelfAcrossPools([]string{"AAA", "CCC"}, []string{"GGG"})
	ids := make([]string, 0, len(pairs))
	for _, p := range pairs {
		ids = append(ids, p.ID)
	}
	if got, want := strings.Join(ids, " "), "F1+F1:self F1+F2:self F2+F2:self R1+R1:self"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
