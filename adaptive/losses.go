package adaptive

import (
	"maps"
	"slices"
	"strings"
	"time"
)

const (
	maxCoalescedLossSpans = 128
	maxScopedExactKeys    = 16384
	maxScopedPerKeySpans  = 8
	maxScopedOwnerSpans   = 32
)

// lossTracker maintains a bounded set of supervision-loss intervals using conservative
// minimum-gap coalescing so active taint evidence is never forgotten under flood conditions.
type lossTracker struct {
	spans []telTimeRange
	limit int
}

func (lt *lossTracker) capLimit() int {
	if lt.limit > 0 {
		return lt.limit
	}
	return maxCoalescedLossSpans
}

func (lt *lossTracker) coalesceOverflow() {
	maxSpans := lt.capLimit()
	for len(lt.spans) > maxSpans {
		bestIdx := 0
		bestGap := lt.spans[1].Start.Sub(lt.spans[0].End)
		for i := 1; i < len(lt.spans)-1; i++ {
			if gap := lt.spans[i+1].Start.Sub(lt.spans[i].End); gap < bestGap {
				bestGap = gap
				bestIdx = i
			}
		}
		if lt.spans[bestIdx+1].End.After(lt.spans[bestIdx].End) {
			lt.spans[bestIdx].End = lt.spans[bestIdx+1].End
		}
		lt.spans = slices.Delete(lt.spans, bestIdx+1, bestIdx+2)
	}
}

func (lt *lossTracker) record(span telTimeRange) {
	if span.Start.IsZero() && span.End.IsZero() {
		return
	}
	if span.End.Before(span.Start) {
		span.End = span.Start
	}
	if n := len(lt.spans); n > 0 {
		last := &lt.spans[n-1]
		if !span.Start.Before(last.Start) {
			if !span.Start.After(last.End) {
				if span.End.After(last.End) {
					last.End = span.End
				}
				return
			}
			lt.spans = append(lt.spans, span)
			lt.coalesceOverflow()
			return
		}
	}
	lt.spans = append(lt.spans, span)
	lt.normalize()
}

func (lt *lossTracker) recordAll(spans []telTimeRange) {
	if len(spans) == 0 {
		return
	}
	for _, sp := range spans {
		if sp.Start.IsZero() && sp.End.IsZero() {
			continue
		}
		if sp.End.Before(sp.Start) {
			sp.End = sp.Start
		}
		lt.spans = append(lt.spans, sp)
	}
	lt.normalize()
}

func (lt *lossTracker) restore(spans []telTimeRange) {
	lt.spans = slices.Clone(spans)
	lt.normalize()
}

func (lt *lossTracker) normalize() {
	if len(lt.spans) <= 1 {
		if len(lt.spans) == 1 && lt.spans[0].Start.IsZero() && lt.spans[0].End.IsZero() {
			lt.spans = nil
		}
		return
	}
	slices.SortFunc(lt.spans, func(a, b telTimeRange) int {
		if c := a.Start.Compare(b.Start); c != 0 {
			return c
		}
		return a.End.Compare(b.End)
	})
	merged := lt.spans[:0]
	for _, sp := range lt.spans {
		if sp.Start.IsZero() && sp.End.IsZero() {
			continue
		}
		if sp.End.Before(sp.Start) {
			sp.End = sp.Start
		}
		if len(merged) > 0 && !sp.Start.After(merged[len(merged)-1].End) {
			if sp.End.After(merged[len(merged)-1].End) {
				merged[len(merged)-1].End = sp.End
			}
			continue
		}
		merged = append(merged, sp)
	}
	lt.spans = merged
	lt.coalesceOverflow()
}

func (lt *lossTracker) compactBefore(cutoff time.Time) {
	if cutoff.IsZero() || len(lt.spans) == 0 {
		return
	}
	kept := lt.spans[:0]
	for _, sp := range lt.spans {
		if !sp.End.IsZero() && sp.End.Before(cutoff) {
			continue
		}
		kept = append(kept, sp)
	}
	lt.spans = kept
}

func (lt *lossTracker) export() []telTimeRange {
	if len(lt.spans) == 0 {
		return nil
	}
	return slices.Clone(lt.spans)
}

// Budgets are local to a namespace. Filling one partition must not change
// another's precision, even when the noisy stream arrives first. Once full,
// coalesce only new keys. This needs no LRU order in the checkpoint.
type scopedLossTable map[string]map[string]*lossTracker

const ownerWildcard = "\x00*\x00*"

func (t *scopedLossTable) tracker(key string) *lossTracker {
	owner, _, _ := strings.Cut(key, "\x00")
	if *t == nil {
		*t = make(scopedLossTable)
	}
	partition := (*t)[owner]
	if partition == nil {
		partition = make(map[string]*lossTracker)
		(*t)[owner] = partition
	}
	if tr := partition[key]; tr != nil {
		return tr
	}
	limit := maxScopedPerKeySpans
	wildcard := owner + ownerWildcard
	exact := len(partition)
	if partition[wildcard] != nil {
		exact--
	}
	if exact >= maxScopedExactKeys || key == wildcard {
		key = wildcard
		if tr := partition[key]; tr != nil {
			return tr
		}
		limit = maxScopedOwnerSpans
	}
	tr := &lossTracker{limit: limit}
	partition[key] = tr
	return tr
}

func (t *scopedLossTable) record(key string, span telTimeRange) {
	t.tracker(key).record(span)
}

func (t scopedLossTable) compactBefore(cutoff time.Time) {
	for owner, partition := range t {
		for key, tr := range partition {
			tr.compactBefore(cutoff)
			if len(tr.spans) == 0 {
				delete(partition, key)
			}
		}
		if len(partition) == 0 {
			delete(t, owner)
		}
	}
}

func (t scopedLossTable) export() map[string][]telTimeRange {
	if len(t) == 0 {
		return nil
	}
	n := 0
	for _, partition := range t {
		n += len(partition)
	}
	out := make(map[string][]telTimeRange, n)
	for _, partition := range t {
		for key, tr := range partition {
			out[key] = tr.export()
		}
	}
	return out
}

func (t *scopedLossTable) restore(in map[string][]telTimeRange) {
	*t = nil
	// Excess keys may share an existing wildcard. Merge in a stable order
	// so both exact-key selection and interval coalescing are reproducible.
	for _, key := range slices.Sorted(maps.Keys(in)) {
		t.tracker(key).recordAll(in[key])
	}
}
