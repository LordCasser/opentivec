# Design

## Context

See `proposal.md` for motivation. Currently, device tokens only encode `deviceID` and `expiresAt`, recovery probation tracks a single slot per device, and fingerprint writes during probation overwrite the confirmed baseline fingerprint.

## Goals / Non-Goals

**Goals:**
- Separate `DeviceID`, `TokenID`, and fingerprint `Features` across token signing, `Store` state, and `telemetry`.
- Enforce acyclic dependencies across `collect`, `infer`, `telemetry`, `opentivec`, and `train`.
- Preserve zero external dependencies in root `go.mod`.

**Non-Goals:**
- Distributed hot-reloading across multi-instance clusters.
- Offline training pipelines for `RiskScorer` and `TypeClassifier` in this change.

## Decisions

1. **Four-Part Device Token with Legacy Read Support (`token.go`)**
   - Newly issued tokens encode `deviceID.tokenID.issuedUnix.expiresUnix` with a 128-bit random `tokenID` and explicit `issuedUnix`. Legacy two-part tokens remain readable during rollout, and parent-domain cookie upgrades preserve `TokenID` and `IssuedAt`.

2. **Per-Credential Probation Table & Baseline Isolation (`store.go`, `store/memory`, `store/redis`)**
   - `MarkRecovered` and `CheckTwin` key probation records by `tokenDigest` (bounded per device) so concurrent recoveries and original-credential returns are detected without overwriting prior slots.
   - `RecoverFingerprint` matches against confirmed baselines and returns `Candidate` features.
   - `StoreFingerprint` isolates active probation observations from confirmed baseline fingerprints until the probation window expires without conflict.

3. **Dedicated `telemetry` Package (`telemetry/`)**
   - `Event` (`finger`, `recover`, `twin_split`) lives in `telemetry` (importing only stdlib and `fingerprint`) so both `opentivec` and `train` share exact types without `train` importing `Engine` or `Store`.

4. **Authoritative Profile Ownership in `infer.MatcherModel` (`infer/`)**
   - `MatcherModel` embeds `fingerprint.Profile`, `FeatureWeights`, and pairwise weights. `Engine` adopts the matcher's profile when `Config.FingerprintProfile` is unset and fails fast if an explicit profile conflicts.

5. **Evidence-Graded Offline Training & Fallback Gate (`train/`, `cmd/otv-train`)**
   - `train` pairs `finger` sequences by `(Owner, DeviceDigest, TokenDigest)`, turns `twin_split`-linked `recover` events into hard negatives, leaves unsplit recoveries unlabeled, and disables learned pairwise weights (`Learned: false`) when negative evidence is sparse or underperforms the calibrated profile rule baseline.

6. **Standalone `collect` & Pure-Data `vec.Input` (`collect/`, `vec/`)**
   - `collect` provides `ObserveRequest` and `ParseReport` along with unified UA and cross-layer consistency helpers, allowing `vec.Extract64` and `vec.Extract128` to run without `*http.Request`.

## Risks / Trade-offs

- **[Store Interface Signature Update]** -> Synchronize `store.go`, `store/memory`, `store/redis`, and test stubs together in Groups 1 and 2.
- **[Sparse Twin-Split Negatives]** -> Mitigated by exporting calibrated `FeatureWeights` while falling back to profile-threshold rules when learned classification is not validated.

## Migration Plan

1. Implement `TokenID`, per-credential probation, and baseline fingerprint isolation.
2. Add `telemetry` emission and verify T1-T5 twin-split replay behavior.
3. Implement `infer.Matcher`, `train`, and `cmd/otv-train`.
4. Extract `collect` and decouple `vec` from requiring `*http.Request`.
