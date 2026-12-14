# Spec Delta

## Purpose

Provides read-only advisory entity risk scoring and conservative offline risk model training from `decision`, `ban`, and `lift` telemetry events.

## ADDED Requirements

### Requirement: Read-only risk scorer validates feature-space version and preserves advisory semantics

The `infer` package SHALL provide an immutable `RiskScorer` loaded from a `RiskModel` JSON artifact with an explicit feature-space version identifier, falling back to upward-only heuristic weights when `Learned` is `false`, and `Engine.Evaluate` SHALL attach advisory risk scores without auto-banning or granting trust.

#### Scenario: Mismatched risk feature-space version fails model loading

- **WHEN** `infer.NewRiskScorer` is called with a `RiskModel` carrying an unsupported `FeatureSpace` version
- **THEN** `NewRiskScorer` returns a validation error

#### Scenario: Advisory risk score does not alter allow or trust verdicts

- **WHEN** `Engine.Evaluate` runs with a configured `infer.RiskScorer` on an unbanned request with elevated anomaly signals
- **THEN** `Decision.RiskScore` reflects the elevated risk probability while `Decision.Allowed` remains `true`

### Requirement: Offline risk trainer applies conservative ban/lift pairing and quarantines pre-ban history

The offline risk training pipeline SHALL NOT label all 24-hour pre-ban requests as malicious; it SHALL pair unlifted bans only with direct trigger snapshots (or observations within a tight trigger window), quarantine the surrounding pre-ban window from benign negatives, treat non-false-positive lifts as unlabeled, convert confirmed false-positive lifts into corrective negative samples, and fall back to `Learned: false` if validation separation regresses.

#### Scenario: Pre-ban exploratory request hours before ban is excluded from both positive and negative labels

- **WHEN** an entity makes a clean request 6 hours before a ban and later triggers a ban within a 5-minute trigger window
- **THEN** only the immediate trigger observation is labeled positive (`y=1`), while the 6-hour-earlier request is quarantined rather than labeled malicious or benign

#### Scenario: Policy lift neutralizes ban without generating benign negative label

- **WHEN** a `ban` event is followed by a `lift` event with `FalsePositive: false`
- **THEN** the offline trainer excludes that ban from positive samples and does not emit a negative (`y=0`) sample for it
