# Proposal

## Why

OpenTIVec currently couples HTTP/browser collection, online entity identification, and online SGD model training inside the same in-process hot path. Worse, device tokens lack a unique credential-instance identifier and recovery probation overwrites both the single probation slot and the original device's baseline fingerprint, causing online identity-hijack blind spots under multi-recovery and mislabeling `(A, B)` / `(B, B')` fingerprint pairs during `TwinSplit` learning.

## What Changes

- **Credential-Instance Device Tokens & Multi-Recovery Probation**: Extend signed device tokens with an explicit `TokenID` and `IssuedAt` timestamp (retaining read compatibility with legacy two-part tokens and preserving `TokenID`/`IssuedAt` across subdomain cookie upgrades), and track recovery probation per credential instance in `Store` (`memory` and `redis`).
- **Baseline vs. Probation Fingerprint Isolation**: **BREAKING** (`Store` interface) Update `RecoverFingerprint` to return matched candidate features and update `StoreFingerprint` to accept `tokenDigest` so recovery-probation observations do not overwrite an established device's baseline fingerprint until probation completes without conflict.
- **Shared Training Telemetry (`telemetry`)**: Add a zero-dependency `telemetry` package emitting structured JSONL events (`finger`, `recover`, `twin_split`) keyed by `Owner`, `DeviceDigest`, and `TokenDigest` without exposing raw tokens or identifiers.
- **Read-Only Matcher Inference (`infer`)**: Add `infer.Matcher` and `infer.MatcherModel` embedding an authoritative `fingerprint.Profile`, calibrated float feature weights, and 6-dimensional pairwise parameters, with fail-fast profile conflict checking in `NewEngine`.
- **Offline Matcher Training (`train` & `cmd/otv-train`)**: Add offline dataset pairing, feature stability/entropy weighting, pairwise matcher training with weak-label grading and positive-only fallback safety gates, and the `otv-train matcher` CLI; remove in-process online learning coupling from the core architecture.
- **Standalone Collection & HTTP-Free Vector Extraction (`collect` & `vec`)**: Extract server-side request observation (`collect.ObserveRequest`), browser probe report parsing (`collect.ParseReport`), unified UA/cross-layer consistency parsing, and embedded `collector.js` into `collect`, allowing `vec.Extract64` / `vec.Extract128` to operate on pure observation data without `*http.Request`.

## Capabilities

### New Capabilities

- `token-probation-identity`: Credential-instance device tokens (`TokenID` and explicit `IssuedAt`), multi-recovery conflict detection, and baseline fingerprint isolation during recovery probation.
- `training-telemetry`: Privacy-preserving telemetry event contract (`finger`, `recover`, `twin_split`) capturing credential trajectories and pre-recovery candidate-vs-current fingerprint pairs.
- `offline-matcher-pipeline`: Read-only `infer.Matcher` model loading/execution and offline `train` / `otv-train matcher` dataset pairing, training, evaluation, and safety fallback.
- `request-report-collection`: Standalone `collect` request/report normalization and pure-data `vec` extraction decoupled from `net/http` runtime objects.

### Modified Capabilities

## Impact

- **Core Packages**: `token.go`, `store.go`, `types.go`, `engine.go`, `consistency.go`, `resolver.go`, `middleware/http.go`, `vec/`.
- **New Packages & Binaries**: `telemetry/`, `infer/`, `train/`, `collect/` (including `collect/web`), `cmd/otv-train/`.
- **Storage Backends**: `store/memory` and nested module `store/redis` updated to support per-token probation tracking, baseline fingerprint isolation, and candidate feature return on recovery.
- **Dependencies**: Zero new external dependencies in root `go.mod`.
