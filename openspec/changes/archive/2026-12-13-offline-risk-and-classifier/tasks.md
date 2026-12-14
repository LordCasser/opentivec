# Tasks

## 1. Extended Risk Telemetry Contract

- [x] 1.1 Extend `telemetry/event.go` with `RiskFeatures`, `KindDecision` (`DecisionEvent`), `KindBan` (`BanEvent`), and `KindLift` (`LiftEvent` with explicit `FalsePositive` and `Reason`); verify JSONL round-trip and zero-PII invariants in `telemetry/telemetry_test.go`.

## 2. Read-Only Risk & Classifier Inference Runtimes

- [x] 2.1 Implement `infer/risk.go` (`RiskFeatureSpaceV1`, `RiskInput`, `RiskModel`, `RiskScorer`, `LoadRiskScorer`, `SaveRiskModel`) with feature-space validation and heuristic cold-start fallback; implement `infer/classifier.go` (`ClassifierFeatureSpaceV1`, `ClassifierModel`, `Classifier`, `NewDefaultClassifier`, `LoadClassifier`, `SaveClassifier`) with zero-allocation `PredictLabel` and deprecate mutable `vec.TypeClassifier.Train*`; verify both in `infer/infer_test.go`.
- [x] 2.2 Wire optional `Config.RiskScorer` (`Decision.RiskScore`, `Decision.RiskLearned`), `LiftEntityWithReason`, and `decision`/`ban`/`lift` telemetry emission into `Engine` (`types.go`, `engine.go`); verify advisory-only scoring and lift telemetry flags in `engine_test.go` / `recovery_probation_test.go`.

## 3. Conservative Offline Risk & Classifier Training + CLI

- [x] 3.1 Implement `train/risk.go` (`BuildRiskDataset`, `TrainRisk`) enforcing trigger-window-only ban positives, 24h pre-ban benign quarantine, policy-lift neutralization vs. `FalsePositive` corrective negatives, and evaluation gate fallback; verify all three feedback-label rules in `train/train_test.go`.
- [x] 3.2 Implement `train/classifier.go` (`ClassifierSample`, `LoadClassifierSamples`, `TrainClassifier`) supporting both `collect.RequestObservation` and `vec.EVec128` labeled JSONL records with prior-anchored L2 regularization and accuracy gate; extend `cmd/otv-train` with `risk` and `classifier` subcommands and verify end-to-end in `train/train_test.go` and `cmd/otv-train/main_test.go`.

## 4. Documentation & Final OpenSpec Verification

- [x] 4.1 Update `README.md` to document the decoupled `collect` / `vec` / `infer` / `telemetry` / `train` (`otv-train`) architecture and run full race, benchmark, JS collector, and dependency-DAG verification.
