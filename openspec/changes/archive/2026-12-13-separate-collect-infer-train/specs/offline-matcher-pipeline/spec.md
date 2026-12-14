# Spec Delta

## Purpose

Separates read-only online fingerprint matching inference from offline dataset construction, feature-weight calibration, and pairwise matcher training with strict cold-start and negative-starvation safeguards.

## ADDED Requirements

### Requirement: Read-only matcher model embeds an authoritative fingerprint profile

The system SHALL support loading an immutable `MatcherModel` JSON artifact containing a complete `fingerprint.Profile`, calibrated floating-point feature weights, and pairwise classification parameters, and SHALL fail fast at startup if an explicit engine profile conflicts with the model's profile.

#### Scenario: Engine reuses embedded profile from loaded matcher

- **WHEN** an engine is initialized with a loaded `infer.Matcher` and no explicit `FingerprintProfile`
- **THEN** the engine uses the matcher's embedded `Profile` for both feature parsing and similarity matching

#### Scenario: Conflicting explicit profile and matcher profile fails startup

- **WHEN** an engine is initialized with both an explicit `FingerprintProfile` and an `infer.Matcher` whose feature definitions differ
- **THEN** `NewEngine` returns a configuration validation error

### Requirement: Offline matcher training resolves recovery outcomes and guards against missing hard negatives

The offline training pipeline SHALL pair telemetry events by `(Owner, DeviceDigest, TokenDigest)`, turn uniquely linked `twin_split` recoveries into hard negative pairs, leave unsplit recoveries unlabeled, and fall back to profile-threshold matching with calibrated feature weights when hard negative evidence is insufficient or underperforms baseline evaluation.

#### Scenario: Twin-split recovery becomes a negative pair without polluting stability trajectories

- **WHEN** the offline trainer processes a JSONL log where client B recovered device A and later triggered `twin_split`
- **THEN** `(A, B)` is labeled as a negative pair, B's post-recovery observations are excluded from A's same-device stability sequence, and `(B, B)` is never labeled as a negative pair

#### Scenario: Zero hard negatives triggers safe profile-rule fallback

- **WHEN** `otv-train matcher` runs on an event dataset containing valid same-credential sequences but zero `twin_split` negative pairs
- **THEN** the exported `MatcherModel` includes calibrated `FeatureWeights` while keeping pairwise learned classification disabled in favor of safe profile thresholds
