# Offline Matcher Pipeline Specification (Delta)

## MODIFIED Requirements

### Requirement: Offline matcher training resolves recovery outcomes and guards against missing hard negatives

The matcher training pipeline SHALL deduplicate replayed events by idempotency key, sort events canonically so pairing is independent of event arrival order, pair telemetry events by `(Owner, DeviceDigest, TokenDigest)`, turn uniquely linked `twin_split` recoveries into hard negative pairs, exclude observations marked `Probation: true` (as well as probation trajectories) from positive and stability samples, cap per-entity distinctiveness and sample-weight contributions, support baseline-anchor L2 regularization, and gate candidate models against either calibrated profile rules (offline cold start) or an active incumbent model over an entity-disjoint holdout split.

#### Scenario: Out-of-order twin split before recover produces identical hard negative

- **WHEN** `BuildDataset` processes a stream where `twin_split` arrives before its corresponding `recover` event
- **THEN** `BuildDataset` links the pair identically to chronological arrival and emits `1` hard negative and `0` unlabeled recoveries

#### Scenario: Duplicate replay of identical recover event is deduplicated rather than flagged ambiguous

- **WHEN** `BuildDataset` receives an at-least-once duplicate copy of the exact same `recover` event alongside its `twin_split` event
- **THEN** `BuildDataset` deduplicates the replayed event and produces `1` hard negative and `0` ambiguous recoveries, while still flagging genuinely distinct conflicting `recover` payloads on the same credential as ambiguous

#### Scenario: Hyper-active single device cannot dominate fleet entropy or positive training loss

- **WHEN** a single `(Owner, DeviceDigest)` submits thousands of consecutive fingerprint reports alongside normal fleet devices
- **THEN** per-device distinctiveness capping prevents fleet Shannon entropy collapse while per-entity sample-weight capping bounds that device's total positive weight in `TrainMatcher`
