# Design

## Context

OpenTIVec requires two complementary learning modes operating over a single set of mathematical definitions, model artifacts, and privacy-preserving telemetry contracts:
- **Offline Training (`cmd/otv-train` + `train`)**: Consumes historical JSONL telemetry or labeled datasets to produce baseline `infer.MatcherModel`, `infer.RiskModel`, and `infer.ClassifierModel` artifacts.
- **Online Continuous Learning (`adaptive` + `train`)**: Consumes live `telemetry.Event` streams asynchronously, adapts `Matcher` and `RiskScorer` to shifting production environments using rolling windows, and atomically publishes gated read-only `infer` snapshots to `Engine` while `Classifier` remains offline-supervised.

Empirical verification on the current codebase revealed four design constraints that shape this architecture:
1. **Rolling-Window Re-fitting Over Per-Sample SGD**: On 6-dimensional `Matcher` and 13-dimensional `Risk` models, 250-epoch batch optimization over 1,000–10,000 samples takes ~14–157 ms on a single CPU core (with most allocations previously coming from redundant `maps.Clone` calls in `BuildDataset`). Rolling-window re-fitting naturally resolves delayed label reversals (`T0` allowed -> `T0+6h` banned -> `T0+7h` policy lift) that irreversible per-sample SGD cannot unlearn.
2. **Three Distinct Time Horizons**: Credential probation lifetime (`7d` in `Store`), delayed feedback correlation (`7d` for `recover/twin_split`, `24h` for `ban/lift`, `5m` for `Ban` trigger lookup), and active training sample retention (`TrainWindow`) have different lifespans. Recording `Probation: bool` directly on `FingerEvent` from `Store` prevents a probation credential from turning into a false positive trajectory when `T0 recover` slides out of the training window.
3. **Parse vs. Semantic Profile Compatibility**: `infer.CompatibleProfiles` validates digest parsing (`FeatureHexChars` and active feature keys) but allows changes to `StableWeight`, base integer `Weights`, or `MinCommon` that alter `ExtractPairFeatures` coordinates and hard safety floors. Online hot-swapping MUST freeze the normalized base `fingerprint.Profile` (`infer.SameBaseProfile`).
4. **Loss-Aware Asynchronous Consumption**: Non-blocking bounded channels prevent learning backpressure from stalling live HTTP traffic, but dropped feedback events (`ban`, `lift`, `twin_split`) invalidate "no negative feedback observed == benign" assumptions during the drop window.

## Goals / Non-Goals

- **Goals**:
  - Maintain a strictly acyclic zero-dependency package graph where `Engine` (`models.go`) is the sole owner of active `ModelSnapshot`s and neither `opentivec` nor `infer` imports `train` or `adaptive`.
  - Guarantee single-snapshot version consistency within each logical `Engine` operation (`Evaluate` and `ProcessFingerReport` / `ReportHandler`) with `0 allocs/op` lock-free snapshot reads.
  - Ensure `BuildDataset` and `BuildRiskDataset` produce deterministic outputs regardless of event arrival order or duplicate at-least-once event delivery.
  - Guarantee online/offline replay parity: given identical initial models, event sequences (without channel drops), window bounds, and evaluation timestamps, `adaptive.Learner` and offline `train` replay produce identical train/validation sample sets and identical model predictions.
- **Non-Goals**:
  - Online unsupervised self-training of the 7-class `Classifier` (remains offline-supervised via `otv-train classifier`).
  - Bundling external message-broker clients (Kafka, Redis Streams, S3) inside the zero-dependency root module.
  - Per-sample incremental SGD optimizers in Phase 1 of online continuous learning (deferred until rolling-window latency or memory budgets require them).

## Decisions

### 1. Single-Owner `ModelSnapshot` with Frozen Base Profile & Digest Blocklist (`models.go`)

- `Engine` holds `models atomic.Pointer[ModelSnapshot]` protected on writes by a control-plane `modelMu sync.Mutex`.
- Each `infer.Matcher`, `infer.RiskScorer`, and `infer.Classifier` precomputes an immutable canonical SHA-256 parameter `Digest() string` at construction time.
- `Engine.UpdateMatcher(next)` verifies `infer.SameBaseProfile(e.fpProfile, next.Profile())` and rejects digests present in `blockedDigests`.
- `Engine.RollbackModels()` restores the previous `ModelSnapshot` from a bounded history ring (`maxModelHistory = 16`), increments `Generation`, and adds the rolled-back model digest(s) to `blockedDigests` so the next training tick cannot immediately re-publish the same faulty model.
- `Engine.ProcessFingerReport` loads `snap := e.models.Load()` once and threads `snap.fpMatcher` through both `EnsureDeviceClaims` recovery and `RecordFingerprintClaims` churn checks; `middleware.Handler.ReportHandler` delegates to `ProcessFingerReport`.

### 2. Self-Describing Probation Telemetry & Two-Lane `ChannelSink`

- `ProbationFingerprintStore` (`StoreFingerprintWithStatus`) is implemented by `store/memory` and `store/redis` using the probation lookup already executed inside `StoreFingerprint`, returning `(churn int, probation bool, err error)` with zero extra Redis round-trips. `Engine` populates `FingerEvent.Probation = probation || source == SourceRecover`.
- `telemetry.Event` adds `ID string` (`json:"id,omitempty"`), populated on `Engine` emission via a lock-free boot-nonce + atomic counter. `telemetry.EventKey(ev)` uses `ev.ID` when present or a canonical SHA-256 content+timestamp digest otherwise.
- `telemetry.ChannelSink` separates a dedicated feedback lane (`recover`, `twin_split`, `ban`, `lift`) from a high-volume observation lane (`finger`, `decision`). `Emit` never blocks; any drop increments per-kind counters and merges the event timestamp into bounded `[Start, End]` loss intervals (`FeedbackDrops`, `ObservationDrops`).

### 3. Unified Canonical Dataset, Anti-Poisoning Caps & Entity-Hashed Holdout Gate in `train`

- `BuildDataset` and `BuildRiskDataset` deduplicate events by `telemetry.EventKey`, sort canonically by `(Time, kindRank, EventKey)`, resolve `TwinSplit <-> Recover` order-independently, exclude any `FingerEvent` with `Probation == true` (or within `ProbationTTL` of a `RecoverEvent`) from clean trajectories, and reference immutable `Features` maps without redundant per-pair cloning.
- Anti-poisoning controls in `train`:
  - `MaxObservationsPerDevice` bounds per-device contribution to fleet Shannon entropy (`CalibrateFeatureWeights`) without discarding consecutive pairs needed for `StabilityPairs`.
  - `MaxEntitySampleWeight` bounds total pairwise positive or clean-decision negative sample weight contributed by any single entity so hyper-active bots cannot dominate loss or recall metrics.
- `SplitDatasetByEntity` and `SplitRiskDatasetByEntity` partition samples into disjoint `Train` and `Val` sets by deterministic FNV-1a hashing of the primary entity key (`Owner + "\x00" + DeviceDigest` for Matcher; `Owner + "\x00" + primaryStrongDigest` for Risk), preventing cross-split trajectory leakage.
- `MatcherTrainConfig.Anchor` and `RiskTrainConfig.Anchor` regularize `l2 * (w - w_anchor)` toward the offline baseline (or built-in priors), preventing catastrophic forgetting across quiet windows.
- `EvaluateMatcherIncumbentGate` and `EvaluateRiskIncumbentGate` evaluate candidates on the disjoint `Val` set against the active online incumbent model: when validation samples are below thresholds or metrics regress (`HardNegativeFPR`, `PositiveRecall`, `BalancedAccuracy`, or `Risk AUC`/`ScoreGap`), `adaptive` retains the incumbent snapshot.

### 4. Three-Horizon Window & Resumable `Checkpoint` in `adaptive`

- `adaptive` replaces legacy per-sample SGD types with `Learner`, `Window`, and `Checkpoint`:
  - **Supervision Layer**: Retains `recover` and `twin_split` for `FeedbackWindow` (default `7d`) and `ban`/`lift` for `RiskWindow` (default `48h`, `>= 2 * QuarantineWindow`).
  - **Trigger Index**: Retains the latest `DecisionEvent.Risk` per primary identifier for `TriggerWindow` (default `5m`) so incoming `BanEvent`s without inline `Trigger` capture exact point-in-time trigger features before raw decisions are downsampled.
  - **Observation & Maturity Reservoir**: Retains bounded per-device `FingerEvent` trajectories and stratified `DecisionEvent` candidates. Candidate `DecisionEvent`s enter `BuildRiskDataset` as eligible `y=0` negatives only after `Now.Sub(ev.Time) >= RiskMaturity` (default `24h`, aligned with `QuarantineWindow`) and only if their `[ev.Time, ev.Time + RiskMaturity]` span does not overlap any feedback-drop loss interval.
- `adaptive.Attach(engine, cfg)` atomically wires `ChannelSink` via `engine.AddTelemetrySink`, seeds baseline/anchor models from `engine.Models()`, and publishes admitted candidates to `engine.UpdateMatcher` / `engine.UpdateRiskScorer` while syncing `engine` blocked digests. `adaptive.New(cfg)` runs standalone with caller-supplied publish callbacks and replayable `Checkpoint` cursors.
