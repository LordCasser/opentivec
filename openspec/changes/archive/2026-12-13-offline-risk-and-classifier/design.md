# Design

## Context

Phase 1 decoupled `collect`, `telemetry`, `infer.Matcher`, and `train.TrainMatcher`. Phase 2 completes the read-only inference (`infer/risk.go`, `infer/classifier.go`) and offline training (`train/risk.go`, `train/classifier.go`, `cmd/otv-train`) layers while enforcing three key lessons from the architectural review:
1. **No optimistic 24h pre-ban positive sweep**: Traffic from an entity hours before a ban often includes normal browsing or shared-NAT noise; only point-in-time ban trigger features (or observations within a tight trigger window immediately preceding the ban) qualify as positive risk evidence, while a broader pre-ban quarantine window is excluded from benign negative sampling.
2. **Lift != False Positive by default**: Operational/policy lifts (`FalsePositive == false`) cancel future positive labeling for that ban entity without turning the historical behavior into a benign (`y=0`) sample; only explicit false-positive lifts (`FalsePositive == true`) emit corrective high-weight negative samples.
3. **Independent supervision & explicit feature-space versions**: `TypeClassifier` learns from dedicated labeled datasets (pure `collect.RequestObservation` + Tier-2 context or precomputed `EVec128`), and each model JSON (`MatcherModel`, `RiskModel`, `ClassifierModel`) validates its own `version` and `feature_space` schema identifier on load.

## Goals / Non-Goals

**Goals:**
- Extend `telemetry` with privacy-preserving `decision`, `ban`, and `lift` events carrying `RiskFeatures` snapshots and explicit `LiftEvent.FalsePositive` semantics.
- Provide lock-free, immutable `infer.RiskScorer` and `infer.Classifier` with per-model feature-space version checks and zero-allocation hot-path scoring.
- Implement conservative offline `train.TrainRisk` and `train.TrainClassifier` with admission gates and `otv-train risk` / `otv-train classifier` CLI subcommands.
- Maintain zero external dependencies in root `go.mod` and acyclic package imports.

**Non-Goals:**
- Auto-banning or allowlisting from advisory `RiskScore` (risk scores remain strictly upward-only / advisory).
- Unsupervised pseudo-labeling of 7-class `EntityType` from unverified traffic logs.

## Decisions

1. **Shared `telemetry.RiskFeatures` Snapshot (`telemetry/event.go`)**
   - Define `telemetry.RiskFeatures` (13 normalized primitives: churn count, missing feature rate, linked accounts/IPs, busy-IP new identity, prior bans, and client/cross-layer anomaly booleans) in `telemetry` (or `infer` / `telemetry` without circular imports: defining `RiskFeatures` in `infer` or `telemetry`? Wait: `infer` only imports stdlib + `fingerprint` + `vec`; if `infer.RiskInput` lives in `infer` and `telemetry.DecisionEvent` embeds `Risk telemetry.RiskFeatures`, or `telemetry` defines pure-data `RiskFeatures` and `infer` accepts `infer.RiskInput`, `train` converts `telemetry.RiskFeatures` -> `infer.RiskInput`! That keeps `infer` completely independent of `telemetry`, and `telemetry` completely independent of `infer`!).

2. **Conservative Ban/Lift Pairing in `train/risk.go`**
   - `BanEvent` records `Scope`, `EntityID`, `Source`, `Reason`, digested `Identifiers`, and optional `Trigger *RiskFeatures`.
   - When `BanEvent.Trigger` is present (or a `DecisionEvent` shares a strong identifier within `TriggerWindow`, default `5m`, immediately before `BanEvent.Time`), it forms a candidate positive sample—UNLESS that `(Scope, EntityID)` was later lifted!
   - If `(Scope, EntityID)` was lifted with `FalsePositive == false` (operational/policy lift), the ban is treated as **neutral/unlabeled** (neither `y=1` nor `y=0`).
   - If `(Scope, EntityID)` was lifted with `FalsePositive == true`, the ban's trigger snapshot is converted into a high-weight corrective negative sample (`y=0`, default weight `2.0`).
   - Clean `DecisionEvent` records (`Allowed == true`) form benign negative samples (`y=0`) ONLY if none of their identifiers ever appear in a `BanEvent` within `QuarantineWindow` (default `24h` around any ban), preventing pre-ban exploratory requests from polluting either positive or negative classes.

3. **Immutable `infer.Classifier` & Feature-Space Constraints (`infer/classifier.go`)**
   - `infer.ClassifierModel` stores `Version: 1`, `FeatureSpace: "evec128.v1"`, `Labels: [7]vec.EntityType`, `Bias: [7]float32`, `Weights: [7][128]float32`, and `Learned: bool`.
   - `infer.NewClassifier` rejects mismatched `Version`, `FeatureSpace`, `Labels`, or NaN/Inf weights, and `PredictLabel(v vec.EVec128)` runs in 0 heap allocations.
   - `train.TrainClassifier` reads JSONL `ClassifierRecord` lines (supporting either `Vector *vec.EVec128` or `Observation collect.RequestObservation` + optional browser `Features`/`Signals` context + `Label vec.EntityType` + optional `Weight`), applies L2-regularized Softmax cross-entropy anchored toward calibrated priors (`L2` toward prior weights so unseen dimensions retain zero-shot domain safety!), and enforces a validation accuracy gate.

4. **Engine Advisory Integration (`engine.go`, `types.go`)**
   - `Config.RiskScorer *infer.RiskScorer` optionally computes `Decision.RiskScore float64` and `Decision.RiskLearned bool` during `Evaluate` without altering `Decision.Allowed` or `Decision.Trust`.
   - `Engine.LiftEntityWithReason(ctx, scope, entityID, reason, falsePositive)` emits `LiftEvent` with explicit `FalsePositive`, while `LiftEntity(ctx, scope, entityID)` defaults to `FalsePositive: false` so routine lifts are never misread as false positives.
