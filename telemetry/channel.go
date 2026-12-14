package telemetry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultChannelBufferSize         = 8192
	defaultFeedbackChannelBufferSize = 1024
	defaultMaxLossRanges             = 64
	lossMergeSlack                   = 5 * time.Minute
)

// EventKey returns a deterministic idempotency key for ev.
// When ev.ID is populated, it returns "id:" + ev.ID; otherwise it computes a canonical
// SHA-256 digest over ev's normalized payload and timestamp so at-least-once delivery replays
// deduplicate without collapsing genuinely distinct events.
func EventKey(ev Event) string {
	if ev.ID != "" {
		return "id:" + ev.ID
	}
	cp := ev
	cp.Version = CurrentVersion
	cp.Time = ev.Time.UTC()
	raw, err := json.Marshal(cp)
	if err != nil {
		return string(ev.Kind) + ":" + ev.Owner + ":" + ev.Time.UTC().Format(time.RFC3339Nano)
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:16])
}

// TimeRange represents an inclusive timestamp span [Start, End] during which telemetry events were dropped.
type TimeRange struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Overlaps reports whether [start, end] intersects r.
func (r TimeRange) Overlaps(start, end time.Time) bool {
	if r.Start.IsZero() && r.End.IsZero() {
		return false
	}
	if end.Before(start) {
		start, end = end, start
	}
	return !end.Before(r.Start) && !start.After(r.End)
}

// ChannelConfig configures a non-blocking bounded ChannelSink.
type ChannelConfig struct {
	// Target receives asynchronously drained events. Required for delivery.
	Target Sink
	// BufferSize bounds the high-volume observation queue (finger, decision). Defaults to 8192.
	BufferSize int
	// FeedbackBufferSize bounds the high-priority supervision queue (recover, twin_split, ban, lift).
	// Defaults to 1024.
	FeedbackBufferSize int
	// MaxLossRanges bounds the number of recorded [Start, End] drop intervals per lane. Defaults to 64.
	MaxLossRanges int
	// OnDrop receives discarded events on the producer goroutine. It must not
	// wait for delivery or call back into the channel.
	OnDrop func(Event)
}

// ChannelStats summarizes emitted, delivered, and dropped event counts and loss intervals.
type ChannelStats struct {
	Emitted             uint64               `json:"emitted"`
	Delivered           uint64               `json:"delivered"`
	Dropped             uint64               `json:"dropped"`
	DroppedFeedback     uint64               `json:"dropped_feedback"`
	DroppedObservations uint64               `json:"dropped_observations"`
	EmittedByKind       map[EventKind]uint64 `json:"emitted_by_kind"`
	DroppedByKind       map[EventKind]uint64 `json:"dropped_by_kind"`
	FeedbackLosses      []TimeRange          `json:"feedback_losses,omitempty"`
	ObservationLosses   []TimeRange          `json:"observation_losses,omitempty"`
}

// ChannelSink is a non-blocking, bounded asynchronous Sink that prioritizes supervision feedback
// ahead of background observations and records explicit drop time intervals under backpressure.
type ChannelSink struct {
	target        Sink
	onDrop        func(Event)
	feedbackCh    chan Event
	obsCh         chan Event
	flushCh       chan chan struct{}
	stopCh        chan struct{}
	doneCh        chan struct{}
	maxLossRanges int

	emitted             atomic.Uint64
	delivered           atomic.Uint64
	dropped             atomic.Uint64
	droppedFeedback     atomic.Uint64
	droppedObservations atomic.Uint64

	mu                sync.Mutex
	closed            bool
	emittedByKind     map[EventKind]uint64
	droppedByKind     map[EventKind]uint64
	feedbackLosses    []TimeRange
	observationLosses []TimeRange
}

// NewChannelSink creates and starts a background-draining ChannelSink.
func NewChannelSink(cfg ChannelConfig) *ChannelSink {
	obsCap := cfg.BufferSize
	if obsCap <= 0 {
		obsCap = defaultChannelBufferSize
	}
	fbCap := cfg.FeedbackBufferSize
	if fbCap <= 0 {
		fbCap = defaultFeedbackChannelBufferSize
	}
	maxRanges := cfg.MaxLossRanges
	if maxRanges <= 0 {
		maxRanges = defaultMaxLossRanges
	}

	cs := &ChannelSink{
		target:        cfg.Target,
		onDrop:        cfg.OnDrop,
		feedbackCh:    make(chan Event, fbCap),
		obsCh:         make(chan Event, obsCap),
		flushCh:       make(chan chan struct{}),
		stopCh:        make(chan struct{}),
		doneCh:        make(chan struct{}),
		maxLossRanges: maxRanges,
		emittedByKind: make(map[EventKind]uint64, 6),
		droppedByKind: make(map[EventKind]uint64, 6),
	}
	go cs.loop()
	return cs
}

// Emit enqueues ev without blocking. If the lane buffer is full (or the sink is closed),
// ev is discarded immediately and its timestamp is recorded in the lane's loss interval list.
func (cs *ChannelSink) Emit(_ context.Context, ev Event) {
	if cs == nil {
		return
	}
	if ev.Version == 0 {
		ev.Version = CurrentVersion
	}
	isFeedback := IsFeedbackKind(ev.Kind)
	lane := cs.obsCh
	if isFeedback {
		lane = cs.feedbackCh
	}
	// Serialize the nonblocking send with the start of Close's final drain.
	cs.emitted.Add(1)
	cs.mu.Lock()
	cs.emittedByKind[ev.Kind]++
	if !cs.closed {
		select {
		case lane <- ev:
			cs.mu.Unlock()
			return
		default:
		}
	}
	cs.mu.Unlock()
	cs.recordDrop(ev, isFeedback)
}

func (cs *ChannelSink) recordDrop(ev Event, isFeedback bool) {
	if cs.onDrop != nil {
		cs.onDrop(ev)
	}
	cs.dropped.Add(1)
	if isFeedback {
		cs.droppedFeedback.Add(1)
	} else {
		cs.droppedObservations.Add(1)
	}
	ts := ev.Time
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	cs.mu.Lock()
	cs.droppedByKind[ev.Kind]++
	if isFeedback {
		cs.feedbackLosses = mergeLossRange(cs.feedbackLosses, ts, cs.maxLossRanges)
	} else {
		cs.observationLosses = mergeLossRange(cs.observationLosses, ts, cs.maxLossRanges)
	}
	cs.mu.Unlock()
}

func mergeLossRange(ranges []TimeRange, ts time.Time, maxRanges int) []TimeRange {
	if len(ranges) == 0 {
		return []TimeRange{{Start: ts, End: ts}}
	}
	last := &ranges[len(ranges)-1]
	if !ts.Before(last.Start.Add(-lossMergeSlack)) && !ts.After(last.End.Add(lossMergeSlack)) {
		if ts.Before(last.Start) {
			last.Start = ts
		}
		if ts.After(last.End) {
			last.End = ts
		}
		return ranges
	}
	if len(ranges) >= maxRanges {
		// Merge into the tail span when capacity is reached so no loss timestamp is ever forgotten.
		if ts.Before(last.Start) {
			last.Start = ts
		}
		if ts.After(last.End) {
			last.End = ts
		}
		return ranges
	}
	return append(ranges, TimeRange{Start: ts, End: ts})
}

func (cs *ChannelSink) deliver(ctx context.Context, ev Event) {
	if cs.target != nil {
		cs.target.Emit(ctx, ev)
	}
	cs.delivered.Add(1)
}

func (cs *ChannelSink) drainAvailable(ctx context.Context) {
	// This worker is the sole reader. Later arrivals cannot extend a flush.
	feedback, observations := len(cs.feedbackCh), len(cs.obsCh)
	for range feedback {
		cs.deliver(ctx, <-cs.feedbackCh)
	}
	for range observations {
		cs.deliver(ctx, <-cs.obsCh)
	}
}

func (cs *ChannelSink) loop() {
	defer close(cs.doneCh)
	ctx := context.Background()
	for {
		// Control requests must make progress even under sustained feedback.
		select {
		case ack := <-cs.flushCh:
			cs.drainAvailable(ctx)
			close(ack)
			continue
		case <-cs.stopCh:
			cs.drainAvailable(ctx)
			return
		default:
		}
		select {
		case ev := <-cs.feedbackCh:
			cs.deliver(ctx, ev)
			continue
		default:
		}

		select {
		case ev := <-cs.feedbackCh:
			cs.deliver(ctx, ev)
		case ev := <-cs.obsCh:
			cs.deliver(ctx, ev)
		case ack := <-cs.flushCh:
			cs.drainAvailable(ctx)
			close(ack)
		case <-cs.stopCh:
			cs.drainAvailable(ctx)
			return
		}
	}
}

// Flush waits until all events currently buffered in the ChannelSink have been delivered to Target.
func (cs *ChannelSink) Flush(ctx context.Context) error {
	if cs == nil {
		return nil
	}
	ack := make(chan struct{})
	select {
	case cs.flushCh <- ack:
	case <-cs.doneCh:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-ack:
		return nil
	case <-cs.doneCh:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close stops future enqueues, drains remaining buffered events to Target, and waits for worker shutdown.
func (cs *ChannelSink) Close() error {
	if cs == nil {
		return nil
	}
	cs.mu.Lock()
	if !cs.closed {
		cs.closed = true
		close(cs.stopCh)
	}
	cs.mu.Unlock()
	<-cs.doneCh
	return nil
}

// Stats returns a point-in-time snapshot of channel counters and loss intervals.
func (cs *ChannelSink) Stats() ChannelStats {
	if cs == nil {
		return ChannelStats{}
	}
	cs.mu.Lock()
	ebk := maps.Clone(cs.emittedByKind)
	dbk := maps.Clone(cs.droppedByKind)
	fbLosses := make([]TimeRange, len(cs.feedbackLosses))
	copy(fbLosses, cs.feedbackLosses)
	obsLosses := make([]TimeRange, len(cs.observationLosses))
	copy(obsLosses, cs.observationLosses)
	cs.mu.Unlock()

	return ChannelStats{
		Emitted:             cs.emitted.Load(),
		Delivered:           cs.delivered.Load(),
		Dropped:             cs.dropped.Load(),
		DroppedFeedback:     cs.droppedFeedback.Load(),
		DroppedObservations: cs.droppedObservations.Load(),
		EmittedByKind:       ebk,
		DroppedByKind:       dbk,
		FeedbackLosses:      fbLosses,
		ObservationLosses:   obsLosses,
	}
}
