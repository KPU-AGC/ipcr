package output

import (
	"bytes"
	"ipcr-core/engine"
	"strings"
	"testing"
)

func TestJSONScoreFollowsScoredFlag(t *testing.T) {
	for _, tc := range []struct {
		p    engine.Product
		want bool
	}{
		{engine.Product{SequenceID: "s", End: 10, Length: 10}, false},
		{engine.Product{SequenceID: "s", End: 10, Length: 10, Score: 0, Scored: true}, true},
		{engine.Product{SequenceID: "s", End: 10, Length: 10, Score: -3, Scored: true}, true},
	} {
		var buf bytes.Buffer
		if err := WriteJSON(&buf, []engine.Product{tc.p}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(buf.String(), `"score"`); got != tc.want {
			t.Errorf("scored=%t score=%g: score in JSON = %t, want %t", tc.p.Scored, tc.p.Score, got, tc.want)
		}
	}
}
