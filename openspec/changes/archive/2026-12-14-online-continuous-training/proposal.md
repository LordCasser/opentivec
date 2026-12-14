# Proposal

## Why

Phases 1 and 2 decoupled collection (`collect`), read-only inference (`infer`), privacy-preserving event contracts (`telemetry`), and offline batch training (`train` + `cmd/otv-train`), leaving `adaptive` deprecated because its legacy per-sample hooks mixed online serving locks with mislabeled callbacks. However, real-world production deployments require **online continuous learning** from live traffic alongside offline baseline training:
1. `Engine` currently binds `infer.Matcher` and `infer.RiskScorer` statically at startup, without lock-free hot-swapping, single-operation snapshot consistency across multi-step report handling (`EnsureDeviceClaims` + `RecordFingerprintClaims`), base-profile semantic freeze checks, or rollback with bad-model digest blocking.
2. `telemetry` lacks non-blocking bounded asynchronous delivery (`ChannelSink`) with explicit loss-interval accounting, event idempotency keys (`Event.ID`), and self-describing recovery-probation status (`FingerEvent.Probation`) needed when a 7-day probation origin ages out of a shorter training window.
3. `train.BuildDataset` currently depends on `Recover -> TwinSplit` arrival order and treats replayed `Recover` deliveries as ambiguous conflicts, while lacking entity-level statistical caps, entity-hashed train/validation holdout splits, baseline-anchor L2 regularization, and incumbent-comparison gates required for safe automated online publishing.
4. Legacy `adaptive` maintains a separate per-sample SGD codepath over lossy callbacks instead of acting as a clean rolling-window continuous learning runtime over `telemetry.Event` and `train`.

## What Changes

- **P1 — Single-Owner Lock-Free Model Snapshot Lifecycle (`models.go`, `infer/`, `engine.go`, `middleware/`)**:
  - Add deterministic parameter digests on `infer.Matcher`, `infer.RiskScorer`, and `infer.Classifier`, plus `infer.SameBaseProfile` to distinguish inference-semantic profile equality from parse-only compatibility (`CompatibleProfiles`).
  - Make `Engine` (`models.go`) the single owner of published models via one `atomic.Pointer[ModelSnapshot]` with monotonic `Generation`, `UpdateMatcher`, `UpdateRiskScorer`, `UpdateClassifier`, bounded snapshot history, `RollbackModels` with rolled-back digest blocklisting, thread-safe `AddTelemetrySink`, and single-operation snapshot consistency across `Evaluate` and `ProcessFingerReport` (`ReportHandler`).
- **P2 — Self-Describing Probation Telemetry, Non-Blocking `ChannelSink`, and Order/Replay-Safe Datasets (`store/`, `telemetry/`, `train/`)**:
  - Expose active probation status from `Store` (`ProbationFingerprintStore.StoreFingerprintWithStatus`, implemented with zero extra I/O in `store/memory` and `store/redis`) into `telemetry.FingerEvent.Probation`.
  - Add optional `Event.ID` and `telemetry.EventKey` idempotency keys, `telemetry.MultiSink`, and non-blocking two-lane `telemetry.ChannelSink` with per-kind drop counters and explicit dropped time intervals.
  - Make `train.BuildDataset` and `train.BuildRiskDataset` invariant to event arrival order and idempotent under duplicate delivery while eliminating redundant `Features` map cloning.
- **P3 — Online Matcher Continuous Learning (`train/`, `adaptive/`)**:
  - Add per-device distinctiveness contribution caps, per-entity sample weight caps, deterministic entity-hashed train/holdout validation splitting, anchor-model L2 regularization, and incumbent-vs-candidate holdout admission gates in `train`.
  - Rebuild `adaptive` (`learner.go`, `window.go`, `feedback.go`, `checkpoint.go`) as a rolling-window continuous learning runtime supporting both `adaptive.Attach(engine, cfg)` and standalone `adaptive.New(cfg)` without duplicating training math.
- **P4 — Online Risk Continuous Learning, Resumable Checkpoints & Legacy Cleanup (`train/`, `adaptive/`, `README.md`)**:
  - Implement three-horizon rolling window retention (7-day feedback correlation, 5-minute trigger index, bounded 24-hour maturity reservoir), drop-interval tainting for negative-label safety, natural label-reversal handling (`decision -> ban -> policy/false-positive lift`), `Checkpoint` persistence distinct from `infer` models, online-vs-offline replay parity verification, and replacement of legacy `adaptive` types.

## Capabilities

### New Capabilities

- `model-snapshot-lifecycle`: Single-owner `atomic.Pointer[ModelSnapshot]` serving, frozen base-profile hot-swap validation, single-operation snapshot consistency, and digest-blocklisted rollback on `Engine`.
- `online-continuous-learning`: Rolling-window online continuous learning runtime (`adaptive.Learner`, three-horizon window, delayed feedback correlation, holdout incumbent gating, and `Checkpoint` persistence) sharing `train` algorithms with reproducible offline replay parity.

### Modified Capabilities

- `training-telemetry`: Add `Event.ID` idempotency support, `FingerEvent.Probation` self-describing probation status, `MultiSink`, and non-blocking `ChannelSink` with explicit loss-interval tracking.
- `offline-matcher-pipeline`: Make `BuildDataset` order-independent and replay-idempotent, honor `FingerEvent.Probation`, enforce per-entity statistical/sample caps, add entity-hashed holdout splits, anchor L2 regularization, and incumbent evaluation gates.
- `offline-risk-pipeline`: Make `BuildRiskDataset` replay-idempotent, support drop-taint and maturity window filtering, entity-hashed holdout splits, anchor L2 regularization, and incumbent evaluation gates.

## Impact

- **Packages Updated**: `infer/`, `telemetry/`, `store.go`, `store/memory/`, `store/redis/`, root `opentivec` (`models.go`, `engine.go`), `middleware/`, `train/`, `adaptive/`, `README.md`.
- **Dependencies**: Root Go module remains strictly zero-dependency; `opentivec` does not import `train` or `adaptive`, and `train` does not import `opentivec` or `adaptive`.
