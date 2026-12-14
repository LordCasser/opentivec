# Proposal

## Why

With `collect`, `telemetry`, `infer.Matcher`, and `train.TrainMatcher` separated in Phase 1, two remaining models still carry legacy online-learning coupling:
1. Advisory entity risk scoring (`RiskScorer`) still resides only in deprecated `adaptive/risk.go` without an offline telemetry contract (`decision`, `ban`, `lift`), read-only `infer` runtime, or conservative label pairing rules that guard against naive 24-hour pre-ban positive sweeps and operational (non-false-positive) lifts.
2. Multi-class visitor classification (`TypeClassifier`) still exposes mutable online `Train`/`TrainWeighted` methods on `vec.TypeClassifier` without an immutable `infer.Classifier` artifact, explicit feature-space version validation, or an offline `train` / `otv-train classifier` pipeline consuming independent labeled datasets.

## What Changes

- **Extended Risk Telemetry (`telemetry`)**: Extend `telemetry.Event` with `decision`, `ban`, and `lift` event types carrying digested identity references, point-in-time `RiskFeatures` snapshots, ban `EntityID`/`Scope`, and explicit `LiftEvent.FalsePositive` / `Reason` semantics without raw IPs, tokens, or user IDs.
- **Read-Only Advisory Risk Inference (`infer/risk.go` & `Engine`)**: Add immutable `infer.RiskModel` (with explicit `FeatureSpace` version check) and lock-free `infer.RiskScorer` (falling back to bounded upward-only heuristic weights when `Learned` is false), wire optional `Config.RiskScorer` into `Engine.Evaluate` (`Decision.RiskScore`, strictly advisory, never auto-banning or allowlisting), and emit `decision`/`ban`/`lift` telemetry when `Config.Telemetry` is configured.
- **Conservative Offline Risk Training (`train/risk.go` & `cmd/otv-train`)**: Pair `ban` events only to explicit ban-trigger snapshots or bounded immediate trigger observations (never blanket-labeling 24h pre-ban history as malicious), quarantine pre-ban windows from benign negatives, treat `lift` as corrective negative feedback (`y=0`) ONLY when marked `FalsePositive` (excluding policy/operational lifts from negative labels), and apply an AUC/separation admission gate in `otv-train risk`.
- **Read-Only Classifier & Independent Offline Classifier Training (`infer/classifier.go`, `train/classifier.go`, `cmd/otv-train`)**: Add immutable `infer.ClassifierModel` / `infer.Classifier` validating the 128-d `EVec128` feature-space version and 7 canonical `vec.EntityType` classes with zero-allocation `PredictLabel`, add `train.TrainClassifier` and `otv-train classifier` over independent labeled JSONL datasets (accepting pure `collect.RequestObservation` + Tier-2 context or precomputed `EVec128`), deprecate mutable `vec.TypeClassifier.Train*`, and update `README.md` to document the separated `collect` / `infer` / `telemetry` / `train` architecture.

## Capabilities

### New Capabilities

- `offline-risk-pipeline`: Read-only `infer.RiskScorer` model execution, optional advisory `Engine` risk scoring, and conservative offline `train` / `otv-train risk` dataset pairing and gated training.
- `offline-classifier-pipeline`: Read-only `infer.Classifier` model execution with `EVec128` feature-space version validation and offline `train` / `otv-train classifier` supervised training over independent labeled datasets.

### Modified Capabilities

- `training-telemetry`: Add privacy-preserving `decision`, `ban`, and `lift` events with point-in-time `RiskFeatures` and explicit `FalsePositive` lift semantics.

## Impact

- **Packages Updated**: `telemetry/`, `infer/`, `train/`, `cmd/otv-train/`, `vec/`, root `opentivec` (`engine.go`, `types.go`), `README.md`.
- **Dependencies**: Root Go module remains strictly zero-dependency; acyclic package boundaries (`collect` / `vec` / `infer` / `telemetry` / `opentivec` / `train`) remain intact.
