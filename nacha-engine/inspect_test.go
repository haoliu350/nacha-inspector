package engine

import (
	"strings"
	"testing"
)

func TestFieldBoundaries(t *testing.T) {
	for key, fields := range layouts {
		last := 0
		for _, f := range fields {
			if f.end <= last {
				t.Fatalf("%s: invalid end of %s", key, f.name)
			}
			last = f.end
		}
		if last != 94 {
			t.Fatalf("%s ends at %d", key, last)
		}
	}
}

func TestShortRecords(t *testing.T) {
	for _, prefix := range []string{"101", "5220", "627", "798C01", "799R01", "8220", "9000"} {
		full := prefix + strings.Repeat(" ", 94-len(prefix))
		for width := 1; width <= 94; width++ {
			r := Positions([]byte(full[:width]))[0]
			var source strings.Builder
			for _, f := range r.Fields {
				source.WriteString(f.Raw)
			}
			if r.Layout == "raw" || source.String() != full[:width] {
				t.Fatalf("lost fields at %s width %d", prefix, width)
			}
		}
	}
}
