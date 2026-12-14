# Tasks

## 1. Token Credential Instance & Multi-Recovery Probation

- [x] 1.1 Extend `token.go` with `DeviceTokenClaims` (`DeviceID`, `TokenID`, `IssuedAt`, `ExpiresAt`), four-part token sealing/opening, legacy two-part token fallback, and credential-preserving re-sealing; verify with unit tests in `token_test.go` covering same-second uniqueness, lifetime config changes, and subdomain re-sealing.
- [x] 1.2 Update `Store.MarkRecovered` and `Store.CheckTwin` in `store.go`, `store/memory/memory.go`, and `store/redis/redis.go` to track bounded per-`tokenDigest` probation records and detect both original-owner and multi-recovery conflicts; verify with unit tests reproducing all three multi-device counterexamples.
- [x] 1.3 Wire `DeviceTokenClaims` and `tokenDigest` through `Engine` (`engine.go`) and update mock stores in `engine_test.go` and `middleware/http_test.go`; verify `go test ./...` passes.

## 2. Recovery-Period Baseline Fingerprint Isolation

- [x] 2.1 Update `RecoverMatch` (`types.go`) to carry `Candidate fingerprint.Features` and update `Store.StoreFingerprint` (`store.go`, `store/memory/memory.go`, `store/redis/redis.go`) to accept `tokenDigest` and isolate probation fingerprint observations from confirmed baseline fingerprints until probation expires unsplit.
- [x] 2.2 Update `Engine.EnsureDevice` and `Engine.RecordFingerprint` to pass `tokenDigest` and preserve original baseline fingerprints across recovery and `TwinSplit`; verify with unit tests in `store/memory/memory_test.go` and `engine_test.go` covering active probation isolation, post-expiry promotion, and post-split baseline integrity.

## 3. Shared Telemetry Event Contract & Engine Emission

- [x] 3.1 Create `telemetry` package (`telemetry/event.go`, `telemetry/sink.go`) defining `Event` (`finger`, `recover`, `twin_split`), JSONL reader/writer helpers, and `Sink` interface; verify JSON round-trip and digest-only privacy invariants with `telemetry/event_test.go`.
- [x] 3.2 Integrate `telemetry.Sink` into `Engine` (`Config.Telemetry`) across `EnsureDevice`, `RecordFingerprint`, and `splitTwin` (tracking identity source `cookie|restore|recover|fresh`); verify with an end-to-end T1–T5 twin-split replay test asserting `(A, B)` recovery capture and unpolluted credential trajectories.

## 4. Read-Only Inference Matcher

- [x] 4.1 Create `infer` package (`infer/matcher.go`) implementing `MatcherModel` JSON load/save and lock-free `infer.Matcher` (`Same`, `Churned`, `Probability`, `Profile`) with safety floors and calibrated-profile fallback when `Learned` is false; verify deterministic parity and serialization in `infer/matcher_test.go`.
- [x] 4.2 Integrate `infer.Matcher` into `opentivec.Config` with single-authority `Profile` adoption and fail-fast conflict validation in `NewEngine`; verify with unit tests in `engine_test.go`.

## 5. Offline Matcher Training & CLI

- [x] 5.1 Implement `train` package (`train/dataset.go`, `train/weights.go`, `train/matcher.go`, `train/evaluate.go`) to pair JSONL telemetry trajectories by `(Owner, DeviceDigest, TokenDigest)`, extract `twin_split` hard negatives, grade optional weak negatives, calibrate feature stability/entropy weights, and apply the offline evaluation fallback gate; verify with unit tests in `train/train_test.go` covering both T1–T5 twin-split logs and zero-negative datasets.
- [x] 5.2 Implement `cmd/otv-train/main.go` (`otv-train matcher --events ... --out ...`) and update `examples/e2e-server` / remove online `adaptive` coupling from core workflows; verify CLI execution end-to-end via `go test ./cmd/otv-train/...` and `go build ./cmd/otv-train`.

## 6. Standalone Collection & HTTP-Free Vector Extraction

- [x] 6.1 Create `collect` package (`collect/ua.go`, `collect/transport.go`, `collect/consistency.go`, `collect/request.go`, `collect/report.go`, and `collect/web/`) providing `ObserveRequest` and `ParseReport` without `Engine` dependencies while keeping `web/` backward-compatible; verify with `collect/collect_test.go` and `node --test web/collector_test.mjs`.
- [x] 6.2 Refactor `vec` (`vec/input.go`, `vec/extract.go`) to extract `EVec64` and `EVec128` directly from `collect.RequestObservation` without requiring `*http.Request` (preserving zero-allocation benchmarks and prefix identity) and wire `middleware` and `Engine` to reuse `collect`; verify `go test ./...` and `node --test web/collector_test.mjs` pass completely.

## Workflow follow-up

- Archive the `separate-collect-infer-train` change into `openspec/specs/` after review and acceptance.
