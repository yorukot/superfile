package filepanel

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSplitHighlightUsesByteOffsets(t *testing.T) {
	for _, tt := range []struct {
		path      string
		positions []int
		want      []highlightSegment
	}{
		{"main.go", []int{0, 1}, []highlightSegment{{"ma", true}, {"in.go", false}}},
		{"é_y", []int{3}, []highlightSegment{{"é_", false}, {"y", true}}},
		{"x\xffy", []int{2}, []highlightSegment{{"x\xff", false}, {"y", true}}},
		{"\xff\xfey", []int{0}, []highlightSegment{{"\xff", true}, {"\xfey", false}}},
	} {
		assert.Equal(t, tt.want, splitHighlight(tt.path, tt.positions), "%q", tt.path)
	}
}
