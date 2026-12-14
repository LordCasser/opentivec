package train_test

import (
	"slices"
	"testing"
	"time"

	"github.com/yaklang/opentivec/telemetry"
	"github.com/yaklang/opentivec/train"
)

func TestRiskTriggerUncertaintyAcrossIdentifiers(t *testing.T) {
	start := time.Unix(1_800_000_000, 0)
	decision := func(id string, sec int, refs ...telemetry.DigestRef) telemetry.Event {
		return telemetry.Event{
			ID: id, Owner: "site", Time: start.Add(time.Duration(sec) * time.Second), Kind: telemetry.KindDecision,
			Decision: &telemetry.DecisionEvent{Allowed: true, Identifiers: refs},
		}
	}
	ban := func(id string, sec int, ref telemetry.DigestRef) telemetry.Event {
		return telemetry.Event{
			ID: id, Owner: "site", Time: start.Add(time.Duration(sec) * time.Second), Kind: telemetry.KindBan,
			Ban: &telemetry.BanEvent{Scope: "site", EntityID: id, Identifiers: []telemetry.DigestRef{ref}},
		}
	}
	subject := telemetry.DigestRef{Kind: "subject", Digest: "s"}
	device := telemetry.DigestRef{Kind: "device", Digest: "d"}
	session := telemetry.DigestRef{Kind: "session", Digest: "z"}
	other := telemetry.DigestRef{Kind: "device", Digest: "other"}
	account := telemetry.DigestRef{Kind: "account", Digest: "x"}

	// Tied decisions rank d4 > d3 > d2 > d1 > d0. The first three bans
	// in the chain share a decision through subject, device, then session.
	raw := []telemetry.Event{
		decision("d0", 0, subject, other),
		decision("d1", 0, session),
		decision("d2", 0, device, session),
		decision("d3", 0, subject, device),
		decision("d4", 0, subject, account),
		ban("first", 10, subject),
		decision("new", 11, device),
		ban("fresh", 12, device),
		ban("middle", 13, device),
		ban("tail", 14, session),
		ban("last", 15, session),
		ban("other", 16, other),
		{
			ID: "lift", Owner: "site", Time: start.Add(time.Minute), Kind: telemetry.KindLift,
			Lift: &telemetry.LiftEvent{Scope: "site", EntityID: "tail", FalsePositive: true},
		},
	}
	for _, missingBan := range []bool{false, true} {
		name := "missing_newer_decision"
		full := slices.Clone(raw)
		partial := slices.Delete(slices.Clone(raw), 4, 5)
		opts := train.RiskDatasetOptions{
			ScopedCandidateLosses: map[string][]telemetry.TimeRange{
				"site\x00subject\x00s": {{Start: start, End: start}},
			},
		}
		wantTrigger, wantLabel := "id:last", 1.0
		if missingBan {
			name = "missing_earlier_ban"
			lost := ban("lost", 5, account)
			full = append(full, lost)
			partial = slices.Clone(raw)
			opts = train.RiskDatasetOptions{
				ScopedTriggerLosses: map[string][]telemetry.TimeRange{
					"site\x00account\x00x": {{Start: lost.Time, End: lost.Time}},
				},
			}
			wantTrigger, wantLabel = "id:tail", 0
		}
		t.Run(name, func(t *testing.T) {
			slices.Reverse(partial)
			ds := train.BuildRiskDataset(full, train.RiskDatasetOptions{})
			if !slices.ContainsFunc(ds.Samples, func(s train.RiskSample) bool {
				return s.TriggerEventKey == "id:d1" && s.EventKey == wantTrigger && s.Label == wantLabel
			}) {
				t.Fatalf("unexpected full-evidence pairing: %+v", ds.Samples)
			}
			// A newer request outranks the uncertain match. d0 was never a
			// contender for first and stays available to its other identifier.
			got := train.BuildRiskDataset(partial, opts)
			if len(got.Samples) != 2 || got.Positives != 2 ||
				got.Samples[0].EventKey != "id:fresh" || got.Samples[0].TriggerEventKey != "id:new" ||
				got.Samples[1].EventKey != "id:other" || got.Samples[1].TriggerEventKey != "id:d0" {
				t.Fatalf("expected only the two unambiguous pairs: %+v", got)
			}
		})
	}
}
