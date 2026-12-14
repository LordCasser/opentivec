package opentivec_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yaklang/opentivec"
	"github.com/yaklang/opentivec/fingerprint"
	"github.com/yaklang/opentivec/infer"
	"github.com/yaklang/opentivec/middleware"
	"github.com/yaklang/opentivec/store/memory"
	"github.com/yaklang/opentivec/telemetry"
)

type matcherTrackingStore struct {
	*memory.Store
	mu             sync.Mutex
	recoverMatcher []fingerprint.Matcher
	storeMatcher   []fingerprint.Matcher
	onRecover      func()
}

func (s *matcherTrackingStore) RecoverFingerprint(
	ctx context.Context,
	owner string,
	features fingerprint.Features,
	network string,
	accountDevices []string,
	matcher fingerprint.Matcher,
	now time.Time,
) (opentivec.RecoverMatch, error) {
	s.mu.Lock()
	s.recoverMatcher = append(s.recoverMatcher, matcher)
	hook := s.onRecover
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
	return s.Store.RecoverFingerprint(ctx, owner, features, network, accountDevices, matcher, now)
}

func (s *matcherTrackingStore) StoreFingerprint(
	ctx context.Context,
	owner, deviceDigest, deviceID, tokenDigest string,
	features fingerprint.Features,
	network string,
	matcher fingerprint.Matcher,
	now time.Time,
) (int, error) {
	churn, _, err := s.StoreFingerprintWithStatus(ctx, owner, deviceDigest, deviceID, tokenDigest, features, network, matcher, now)
	return churn, err
}

func (s *matcherTrackingStore) StoreFingerprintWithStatus(
	ctx context.Context,
	owner, deviceDigest, deviceID, tokenDigest string,
	features fingerprint.Features,
	network string,
	matcher fingerprint.Matcher,
	now time.Time,
) (int, bool, error) {
	s.mu.Lock()
	s.storeMatcher = append(s.storeMatcher, matcher)
	s.mu.Unlock()
	return s.Store.StoreFingerprintWithStatus(ctx, owner, deviceDigest, deviceID, tokenDigest, features, network, matcher, now)
}

func buildRawReportPayload(seed string) string {
	var parts []string
	i := 0
	for code := range fingerprint.Weights {
		parts = append(parts, fmt.Sprintf("%s:%08x", code, uint32(i+1)+uint32(len(seed)*97)))
		i++
	}
	var out bytes.Buffer
	for idx, p := range parts {
		if idx > 0 {
			out.WriteByte(',')
		}
		out.WriteString(p)
	}
	return out.String()
}

func TestModelHotSwapFrozenProfileRollbackAndBlocklist(t *testing.T) {
	base := fingerprint.DefaultBrowserProfile()
	m1, err := infer.NewMatcher(infer.MatcherModel{
		Profile:        *base,
		FeatureWeights: map[string]float64{"gl": 2.9},
		Learned:        false,
	})
	if err != nil {
		t.Fatalf("NewMatcher m1: %v", err)
	}
	m2, err := infer.NewMatcher(infer.MatcherModel{
		Profile:        *base,
		FeatureWeights: map[string]float64{"gl": 2.5, "cv": 1.8},
		Weights:        [infer.MatcherDim]float64{4.0, 2.0, 0.5, 0.2, -3.0, 0.2},
		Bias:           -2.4,
		Learned:        true,
	})
	if err != nil {
		t.Fatalf("NewMatcher m2: %v", err)
	}

	// Altered StableWeight (3 -> 4): parse-compatible, but inference semantics incompatible.
	badProf := fingerprint.DefaultBrowserProfile()
	badProf.StableWeight = 4
	mBadProfile, err := infer.NewMatcher(infer.MatcherModel{
		Profile: *badProf,
		Learned: false,
	})
	if err != nil {
		t.Fatalf("NewMatcher badProf: %v", err)
	}

	eng, err := opentivec.NewEngine(opentivec.Config{
		Secret:  "test-secret-models",
		Store:   memory.New(),
		Matcher: m1,
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	if snap := eng.Models(); snap.Generation != 1 || snap.MatcherDigest != m1.Digest() {
		t.Fatalf("unexpected initial snapshot: %+v", snap)
	}

	// Reject altered StableWeight.
	if _, err := eng.UpdateMatcher(mBadProfile); !errors.Is(err, opentivec.ErrIncompatibleProfile) {
		t.Fatalf("expected ErrIncompatibleProfile on StableWeight drift, got %v", err)
	}
	if eng.Models().Generation != 1 {
		t.Fatal("expected failed UpdateMatcher to leave snapshot untouched")
	}

	// Publish m2.
	snap2, err := eng.UpdateMatcher(m2)
	if err != nil || snap2.Generation != 2 || snap2.Matcher != m2 {
		t.Fatalf("UpdateMatcher m2 failed: snap=%+v err=%v", snap2, err)
	}
	// Idempotent duplicate publish does not bump generation.
	snap2Dup, err := eng.UpdateMatcher(m2)
	if err != nil || snap2Dup.Generation != 2 {
		t.Fatalf("expected idempotent UpdateMatcher to stay at gen 2, got %+v err=%v", snap2Dup, err)
	}

	// Rollback restores m1 and blocklists m2's digest.
	rolled, err := eng.RollbackModels()
	if err != nil {
		t.Fatalf("RollbackModels: %v", err)
	}
	if rolled.Generation != 3 || rolled.MatcherDigest != m1.Digest() {
		t.Fatalf("expected rollback to restore m1 at gen 3, got %+v", rolled)
	}
	if !eng.IsModelBlocked(m2.Digest()) {
		t.Fatal("expected rolled-back m2 digest to be blocklisted")
	}

	// Immediate re-publication of equivalent m2 parameters is blocked.
	m2Clone, _ := infer.NewMatcher(m2.Model())
	if _, err := eng.UpdateMatcher(m2Clone); !errors.Is(err, opentivec.ErrModelBlocked) {
		t.Fatalf("expected ErrModelBlocked when re-publishing rolled-back model, got %v", err)
	}

	eng.ClearBlockedModels()
	if _, err := eng.UpdateMatcher(m2Clone); err != nil {
		t.Fatalf("expected UpdateMatcher to succeed after ClearBlockedModels, got %v", err)
	}
}

func TestSingleOperationSnapshotConsistencyInReportHandler(t *testing.T) {
	base := fingerprint.DefaultBrowserProfile()
	m1, _ := infer.NewMatcher(infer.MatcherModel{Profile: *base, FeatureWeights: map[string]float64{"gl": 2.9}})
	m2, _ := infer.NewMatcher(infer.MatcherModel{Profile: *base, FeatureWeights: map[string]float64{"gl": 2.1}})

	ts := &matcherTrackingStore{Store: memory.New()}
	eng, err := opentivec.NewEngine(opentivec.Config{
		Secret:  "test-secret-single-op",
		Store:   ts,
		Matcher: m1,
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	// Swap m1 -> m2 right in the middle of RecoverFingerprint during ReportHandler.
	ts.onRecover = func() {
		_, _ = eng.UpdateMatcher(m2)
	}

	h := middleware.New(eng)
	body, _ := json.Marshal(map[string]string{
		"type": "finger",
		"f":    buildRawReportPayload("seed1"),
	})
	req := httptest.NewRequest(http.MethodPost, middleware.DefaultReportPath, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Host = "example.com"
	req.RemoteAddr = "203.0.113.10:12345"
	rec := httptest.NewRecorder()

	h.ReportHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from ReportHandler, got %d", rec.Code)
	}

	ts.mu.Lock()
	defer ts.mu.Unlock()
	if len(ts.recoverMatcher) != 1 || len(ts.storeMatcher) != 1 {
		t.Fatalf("expected 1 recover and 1 store call, got %d and %d", len(ts.recoverMatcher), len(ts.storeMatcher))
	}
	if ts.recoverMatcher[0] != m1 || ts.storeMatcher[0] != m1 {
		t.Fatalf("single-operation snapshot violated: recover used %p, store used %p (want both m1=%p)",
			ts.recoverMatcher[0], ts.storeMatcher[0], m1)
	}
	if eng.Models().Matcher != m2 {
		t.Fatal("expected subsequent requests to observe hot-swapped m2")
	}
}

func TestConcurrentHotSwapAndEvaluateRaceFree(t *testing.T) {
	base := fingerprint.DefaultBrowserProfile()
	m1, _ := infer.NewMatcher(infer.MatcherModel{Profile: *base, FeatureWeights: map[string]float64{"gl": 2.9}})
	m2, _ := infer.NewMatcher(infer.MatcherModel{Profile: *base, FeatureWeights: map[string]float64{"gl": 2.2}})
	r1 := infer.NewDefaultRiskScorer()
	r2, _ := infer.NewRiskScorer(infer.RiskModel{
		Weights: [infer.RiskDim]float64{1.8, 1.4, 1.1, 0.5, 0.3, 0.3, 1.0, 2.2, 1.3, 1.5, 1.2, 1.2, 1.0},
		Bias:    -2.0,
		Learned: true,
	})

	eng, err := opentivec.NewEngine(opentivec.Config{
		Secret:     "race-secret",
		Store:      memory.New(),
		Matcher:    m1,
		RiskScorer: r1,
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	var emitted atomic.Uint64
	eng.AddTelemetrySink(telemetry.SinkFunc(func(_ context.Context, _ telemetry.Event) {
		emitted.Add(1)
	}))

	var wg sync.WaitGroup
	for g := range 4 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 80 {
				req := httptest.NewRequest(http.MethodGet, "https://example.com/api", nil)
				req.RemoteAddr = fmt.Sprintf("198.51.100.%d:4000", (id*10+i)%250+1)
				rec := httptest.NewRecorder()
				dec, err := eng.Evaluate(rec, req)
				if err != nil || dec.RiskScore <= 0 || dec.RiskScore >= 1 {
					t.Errorf("Evaluate failed: score=%v err=%v", dec.RiskScore, err)
					return
				}
			}
		}(g)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := range 40 {
			if i%2 == 0 {
				_, _ = eng.UpdateMatcher(m2)
				_, _ = eng.UpdateRiskScorer(r2)
			} else {
				_, _ = eng.UpdateMatcher(m1)
				_, _ = eng.UpdateRiskScorer(r1)
			}
		}
	}()
	wg.Wait()
	if emitted.Load() == 0 {
		t.Fatal("expected dynamic telemetry sink to receive decision events")
	}
}
