package store

import (
	"sort"
	"strings"
)

// SkipSummary is what an import or a subscription update left out: the
// reasons with how many entries each took, the commonest first, and the
// entries themselves. A subscription keeps the one of its last update
// (Group.Skipped), so that it can still be looked at after an update nobody
// watched.
type SkipSummary struct {
	Count   int          `json:"count"`
	Reasons []SkipReason `json:"reasons"`
	Items   []SkipItem   `json:"items"` // the first 200
}

type SkipReason struct {
	Reason string `json:"reason"`
	Count  int    `json:"count"`
}

type SkipItem struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// SummariseSkipped groups the parser's "name：reason" lines by reason; nil
// when nothing was skipped.
func SummariseSkipped(skipped []string) *SkipSummary {
	if len(skipped) == 0 {
		return nil
	}
	sum := &SkipSummary{Count: len(skipped), Reasons: []SkipReason{}, Items: []SkipItem{}}
	at := map[string]int{}
	for _, line := range skipped {
		name, reason, ok := strings.Cut(line, "：")
		if !ok {
			name, reason = "", line
		}
		if i, seen := at[reason]; seen {
			sum.Reasons[i].Count++
		} else {
			at[reason] = len(sum.Reasons)
			sum.Reasons = append(sum.Reasons, SkipReason{Reason: reason, Count: 1})
		}
		if len(sum.Items) < 200 {
			sum.Items = append(sum.Items, SkipItem{Name: name, Reason: reason})
		}
	}
	sort.SliceStable(sum.Reasons, func(i, j int) bool { return sum.Reasons[i].Count > sum.Reasons[j].Count })
	return sum
}
