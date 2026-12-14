package train

import (
	"time"

	"github.com/yaklang/opentivec/telemetry"
)

type triggerID struct {
	owner, kind, digest string
}

// Both input streams are in canonical order. Each identifier's stack contains
// decision indices in increasing (time, event key) order. A decision shared
// across stacks is consumed once, then lazily popped on each other identifier.
type triggerPool struct {
	decisions []timedDecision
	window    time.Duration
	next      int
	ready     map[triggerID][]int
	used      []bool

	missingBans       *RiskDatasetOptions
	missingCandidates map[string][]telemetry.TimeRange
}

func newTriggerPool(decisions []timedDecision, window time.Duration) *triggerPool {
	return &triggerPool{
		decisions: decisions,
		window:    window,
		ready:     make(map[triggerID][]int),
		used:      make([]bool, len(decisions)),
	}
}

func (p *triggerPool) take(ban telemetry.Event) int {
	for p.next < len(p.decisions) && !p.decisions[p.next].time.After(ban.Time) {
		td := &p.decisions[p.next]
		for _, r := range td.refs {
			if r.Kind != "" && r.Digest != "" {
				k := triggerID{td.owner, r.Kind, r.Digest}
				p.ready[k] = append(p.ready[k], p.next)
			}
		}
		p.next++
	}

	refs := ban.Ban.Identifiers
	hasStrong := false
	for _, r := range refs {
		if !r.Linked && r.Kind != "" && r.Kind != "ip" && r.Digest != "" {
			hasStrong = true
			break
		}
	}
	best := -1
	for _, r := range refs {
		if r.Linked || r.Kind == "" || r.Digest == "" || (hasStrong && r.Kind == "ip") {
			continue
		}
		k := triggerID{ban.Owner, r.Kind, r.Digest}
		stack := p.ready[k]
		for len(stack) > 0 {
			idx := stack[len(stack)-1]
			td := &p.decisions[idx]
			if ban.Time.Sub(td.time) > p.window {
				stack = nil // All earlier decisions have also expired.
				break
			}
			if !p.used[idx] && !p.possiblyTaken(td, ban.Time) {
				best = max(best, idx)
				break
			}
			p.used[idx] = true
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			delete(p.ready, k)
		} else {
			p.ready[k] = stack
		}
	}
	if best < 0 {
		return -1
	}
	// A missing candidate can displace this choice only if it ranks at
	// least as high. In that case the real decision could still be free.
	if overlapsScopedTriggerLoss(ban.Owner, refs, hasStrong, false, p.decisions[best].time, ban.Time, p.missingCandidates) {
		return -1
	}
	p.used[best] = true
	return best
}

func (p *triggerPool) possiblyTaken(td *timedDecision, at time.Time) bool {
	o := p.missingBans
	return o != nil && (overlapsClosedSpan(td.time, at, o.FeedbackLosses) ||
		overlapsClosedSpan(td.time, at, o.TriggerLosses) ||
		overlapsScopedTriggerLoss(td.owner, td.refs, false, true, td.time, at, o.ScopedTriggerLosses))
}
