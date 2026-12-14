package adaptive_test

import (
	"testing"

	"github.com/yaklang/opentivec"
	"github.com/yaklang/opentivec/adaptive"
	"github.com/yaklang/opentivec/fingerprint"
	"github.com/yaklang/opentivec/infer"
	"github.com/yaklang/opentivec/store/memory"
)

func TestBlockedColdAnchorsAcrossRestart(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	profile := *fingerprint.DefaultBrowserProfile()
	m, err := infer.NewMatcher(infer.MatcherModel{Profile: profile, Learned: true, Bias: 1})
	check(err)
	r, err := infer.NewRiskScorer(infer.RiskModel{Learned: true, Bias: 1})
	check(err)
	e, err := opentivec.NewEngine(opentivec.Config{Secret: "test-only", Store: memory.New(), Matcher: m, RiskScorer: r})
	check(err)
	cold, err := infer.NewMatcher(infer.MatcherModel{Profile: profile})
	check(err)
	_, err = e.UpdateMatcher(cold)
	check(err)
	_, err = e.UpdateRiskScorer(infer.NewDefaultRiskScorer())
	check(err)
	l, err := adaptive.Attach(e, adaptive.Config{})
	check(err)
	defer l.Close()
	for range 2 {
		_, err = e.RollbackModels()
		check(err)
	}

	for _, cp := range []adaptive.Checkpoint{l.Checkpoint(), riskLearner(t, adaptive.Config{}, l).Checkpoint()} {
		if cp.AnchorMatcher == nil || cp.AnchorRisk == nil {
			t.Fatal("missing unblocked incumbent anchors")
		}
		am, err := infer.NewMatcher(*cp.AnchorMatcher)
		check(err)
		ar, err := infer.NewRiskScorer(*cp.AnchorRisk)
		check(err)
		if am.Digest() != m.Digest() || ar.Digest() != r.Digest() {
			t.Fatal("rollback did not preserve the unblocked incumbents as anchors")
		}
	}

	const paused = "no_unblocked_anchor"
	e.BlockModelDigests(m.Digest())
	if step := l.Step(riskEpoch); step.Matcher.Gate.Reason != paused || step.Risk.Gate.Reason == paused {
		t.Fatalf("only matcher should pause: %+v", step)
	}
	e.BlockModelDigests(r.Digest())
	restored := riskLearner(t, adaptive.Config{}, l)
	if cp := restored.Checkpoint(); cp.AnchorMatcher != nil || cp.AnchorRisk != nil {
		t.Fatal("restored a blocked anchor")
	}
	if step := restored.Step(riskEpoch); step.Matcher.Gate.Reason != paused || step.Risk.Gate.Reason != paused {
		t.Fatalf("both models should pause: %+v", step)
	}
	e.ClearBlockedModels()
	if step := l.Step(riskEpoch); step.Matcher.Gate.Reason == paused || step.Risk.Gate.Reason == paused {
		t.Fatalf("both models should resume with cold anchors: %+v", step)
	}
}
