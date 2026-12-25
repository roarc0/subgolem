package refine

import (
	"sort"
	"strings"

	"github.com/roarc0/subgolem/internal/segment"
)

// Keep a stable prefix for prompt caching. Only original speech enters the
// reference, so a bad translation cannot poison later requests.
type transcript struct {
	text    string
	offsets []int
	budget  int
}

func newTranscript(segs []segment.Segment, budget int) transcript {
	if budget <= 0 {
		return transcript{}
	}
	var b strings.Builder
	offsets := make([]int, 0, len(segs)+1)
	for _, s := range segs {
		offsets = append(offsets, b.Len())
		b.WriteString(segment.ShortenRuns(s.Text))
		b.WriteByte('\n')
	}
	return transcript{b.String(), append(offsets, b.Len()), budget}
}

// For long recordings center the reference on the current batch, retaining
// whole cues only. The batch is also sent separately as the translation target.
func (t transcript) window(first, end int) string {
	if len(t.text) <= t.budget {
		return t.text
	}
	mid := (t.offsets[first] + t.offsets[end]) / 2
	start := min(max(0, mid-t.budget/2), len(t.text)-t.budget)
	lo := sort.SearchInts(t.offsets, start)
	hi := sort.SearchInts(t.offsets, start+t.budget+1) - 1
	if hi <= lo {
		return ""
	}
	return t.text[t.offsets[lo]:t.offsets[hi]]
}
