# Model Snapshot Lifecycle Specification

## Purpose

Provides single-owner lock-free model serving, structurally unified executing-matcher identity, normalized frozen-profile hot-swapping, compare-and-swap concurrent publication safety, single-operation version consistency, detachable telemetry fan-out, and invariant-preserving rollback on `Engine`.

## Requirements

### Requirement: Engine owns an atomic immutable model snapshot with a single authoritative executing Matcher identity

The `Engine` SHALL manage active `infer.Matcher`, `infer.RiskScorer`, and `infer.Classifier` instances through a single atomic `ModelSnapshot` with a monotonically increasing `Generation`, SHALL derive `ModelSnapshot.FingerprintMatcher()` strictly from `ModelSnapshot.Matcher` (or a defensive clone of the engine's frozen base `fingerprint.Profile` during cold-start) without storing a separate hidden `fingerprint.Matcher` field, SHALL reject arbitrary wrapped `Config.FingerprintMatcher` types that are neither `*infer.Matcher` nor `*fingerprint.Profile` (as well as any mismatch between `Config.Matcher`, `Config.FingerprintMatcher`, and `Config.FingerprintProfile`), SHALL execute each logical request operation (`Evaluate` and `ProcessFingerReport`) against a single consistent snapshot version, and SHALL return an idempotent unsubscribe callback from `AddTelemetrySink`.

#### Scenario: Wrapped FingerprintMatcher dual-identity configuration is rejected at Engine construction

- **WHEN** `NewEngine` is called with a wrapped `fingerprint.Matcher` struct (`Config{Matcher: modelA, FingerprintMatcher: wrapped{modelB}}` or `Config{FingerprintMatcher: wrapped{modelB}}`)
- **THEN** `NewEngine` returns a validation error so `Engine` can never execute an untracked matcher identity distinct from `ModelSnapshot.MatcherDigest`

#### Scenario: Initial Matcher configured via Config.FingerprintMatcher carries full digest and rollback blocklist protection

- **WHEN** `NewEngine` is initialized with `Config{FingerprintMatcher: mA}` (`Config.Matcher == nil`), transitions `A -> B -> A`, and `RollbackModels` is called twice
- **THEN** the initial snapshot records `mA.Digest()`, the first rollback restores `B` while blocklisting `A`, and the second rollback returns `ErrNoModelHistory` while keeping `B` active

#### Scenario: Custom-threshold Profile passed via Config.FingerprintMatcher normalizes onto Engine base profile and self-restores across Checkpoint

- **WHEN** `NewEngine` is initialized with `Config{FingerprintMatcher: &fingerprint.Profile{SameThreshold: 0.95}}`, attached via `adaptive.Attach`, saved with `SaveCheckpoint`, and reloaded via `adaptive.LoadCheckpoint`
- **THEN** `Engine.FingerprintProfile()` and `ModelSnapshot.Matcher.Profile()` share identical normalized `SameThreshold == 0.95` semantics and `LoadCheckpoint` restores without profile-mismatch error

### Requirement: Matcher hot-swap freezes defensive copies of base profile semantics across all getters and snapshot accessors

The `Engine` SHALL normalize and deep-copy its authoritative `FingerprintProfile` on initialization, on `FingerprintProfile()` reads, and whenever `ModelSnapshot.FingerprintMatcher()` falls back to the cold-start `*fingerprint.Profile` so external callers cannot mutate active weights or thresholds in place, and `NewEngine`, `UpdateMatcher`, and `CompareAndSwapMatcher` SHALL require `infer.SameBaseProfile` equivalence across feature codes, `FeatureHexChars`, base integer feature weights, `StableWeight`, `MinStableEqual`, `MaxStableMismatch`, `MinCommon`, `SameThreshold`, and `ChurnThreshold`.

#### Scenario: Type-asserting ModelSnapshot.FingerprintMatcher to Profile cannot mutate active serving weights

- **WHEN** a caller obtains `Models().FingerprintMatcher().(*fingerprint.Profile)` on a cold-start `Engine` and mutates its `Weights` or `StableWeight`
- **THEN** both the active `ModelSnapshot` matching behavior and `Engine.FingerprintProfile()` remain completely unmodified

#### Scenario: Stale concurrent training job is rejected via compare-and-swap precondition

- **WHEN** a training worker evaluates a candidate against incumbent digest `D0`, an operator concurrently publishes a newer model `D1`, and the worker calls `CompareAndSwapMatcher(D0, candidate)` (or `CompareAndSwapRiskScorer`)
- **THEN** the compare-and-swap call returns `ErrModelPrecondition` without overwriting `D1`

### Requirement: Model rollback and blocklist updates guarantee no blocked digest ever remains actively serving

The `Engine` SHALL retain a bounded history of prior `ModelSnapshot` versions, skip any history entry containing a blocklisted model digest during `RollbackModels` (returning `ErrNoModelHistory` if no unblocked prior snapshot exists), and immediately evict any currently active serving model back to the most recent unblocked history entry (or cold-start fallback) whenever `BlockModelDigests` blocks its digest.

#### Scenario: Blocking the currently active model digest immediately evicts it from Engine.Models and FingerprintMatcher

- **WHEN** `Engine` is initialized with or serving model `A` and `BlockModelDigests(A.Digest())` is invoked
- **THEN** `Engine` atomically evicts `A` from `ModelSnapshot.Matcher` and `ModelSnapshot.FingerprintMatcher()` so `IsModelBlocked(Models().MatcherDigest)` is never `true`

#### Scenario: An attached learner checkpoints during rollback

- **WHEN** an engine rolls back from B to A while an attached learner calls `Checkpoint` or reads the incumbent for `Step`
- **THEN** the learner SHALL observe B without a block on B, or A with B blocked. The engine SHALL capture the model and a copy of the blocklist in one critical section. Request handlers SHALL continue to read the immutable model without taking that lock.
