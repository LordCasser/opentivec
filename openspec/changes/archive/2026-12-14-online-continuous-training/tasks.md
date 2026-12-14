# Tasks

## 1. P1 — Model Snapshot Lifecycle, Frozen-Profile Hot-Swap & Rollback

- [x] 1.1 Add canonical parameter `Digest()` methods on `infer.Matcher`, `infer.RiskScorer`, and `infer.Classifier` plus `infer.SameBaseProfile` (freezing base `fingerprint.Profile` semantics while keeping `CompatibleProfiles` for parse compatibility); verify in `infer/infer_test.go`.
- [x] 1.2 Implement `models.go` and update `engine.go` + `middleware/http.go`: single-owner `atomic.Pointer[ModelSnapshot]` (`Engine.Models`, `UpdateMatcher`, `UpdateRiskScorer`, `UpdateClassifier`, `RollbackModels`, `ClearBlockedModels`, `AddTelemetrySink`) and single-snapshot `ProcessFingerReport` / `Evaluate`; verify concurrent hot-swap `-race`, single-operation consistency, `StableWeight` change rejection, and rollback digest blocking in `models_test.go`.

## 2. P2 — Self-Describing Probation Telemetry, `ChannelSink` & Order/Replay-Safe Datasets

- [x] 2.1 Add `ProbationFingerprintStore` (`StoreFingerprintWithStatus`) to `store.go`, implement zero-extra-IO probation status reporting in `store/memory` and `store/redis`, and wire `FingerEvent.Probation` + lock-free `Event.ID` generation in `engine.go`; verify in `store/memory/memory_test.go` and `recovery_probation_test.go`.
- [x] 2.2 Add `telemetry.EventKey`, `telemetry.MultiSink`, and non-blocking two-lane `telemetry/channel.go` (`ChannelSink` with feedback priority, per-kind drop counters, and `[Start, End]` loss intervals); verify non-blocking backpressure and loss-window accounting in `telemetry/telemetry_test.go`.
- [x] 2.3 Upgrade `train/dataset.go` and `train/risk.go` for deterministic `(Time, EventKey)` ordering and replay deduplication, `FingerEvent.Probation` enforcement (even when `T0 recover` is absent), and zero-redundant-clone `Features` referencing; verify `TwinSplit -> Recover`, duplicate `Recover` replay vs. genuine ambiguity, and truncated probation trajectories in `train/train_test.go`.

## 3. P3 — Anti-Poisoning, Holdout Incumbent Gates & Online Matcher Learning

- [x] 3.1 Add per-device distinctiveness caps, per-entity sample-weight caps, deterministic `SplitDatasetByEntity`, `MatcherTrainConfig.Anchor` L2 regularization, and `EvaluateMatcherIncumbentGate` in `train/`; verify anti-flooding and holdout incumbent gating in `train/train_test.go`.
- [x] 3.2 Implement `adaptive/window.go`, `adaptive/feedback.go`, and `adaptive/learner.go` (`adaptive.New`, `adaptive.Attach`) for rolling-window `Matcher` continuous learning with three-horizon separation and automatic gated hot-swap onto `Engine`; verify end-to-end online `Matcher` adaptation, quiet-window incumbent retention, and flooding resilience in `adaptive/adaptive_test.go`.

## 4. P4 — Online Risk Continuous Learning, Checkpoints, Parity & Cleanup

- [x] 4.1 Add per-entity clean-decision caps, drop-interval taint / maturity filtering, `SplitRiskDatasetByEntity`, `RiskTrainConfig.Anchor` L2 regularization, and `EvaluateRiskIncumbentGate` in `train/risk.go`; wire three-horizon `Risk` rolling learning (`5m` trigger index + `24h` maturity reservoir + `T0 -> T0+6h Ban -> T0+7h Lift` label reversal) into `adaptive/`.
- [x] 4.2 Implement `adaptive/checkpoint.go` (`SaveCheckpoint`, `LoadCheckpoint`, cursor & pending-feedback recovery), remove superseded legacy per-sample SGD files in `adaptive/`, verify online-vs-offline deterministic replay parity in `adaptive/adaptive_test.go`, update `README.md`, and run full `gofmt`, `go vet`, `go test -race ./...`, zero-alloc benchmarks, and JS collector tests.
