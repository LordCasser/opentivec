# Spec Delta

## Purpose

Defines a privacy-preserving, runtime-independent telemetry event contract that links fingerprint observations, recovery candidate pairs, and twin-split outcomes for reproducible offline training.

## ADDED Requirements

### Requirement: Telemetry events record digested credential trajectories without raw secrets

The system SHALL emit structured JSON-serializable telemetry events (`finger`, `recover`, and `twin_split`) scoped by `Owner` using truncated digests (`DeviceDigest` and `TokenDigest`), and MUST NOT include raw cookies, raw tokens, or raw user identifiers.

#### Scenario: Finger report emits credential-scoped observation event

- **WHEN** a client submits a valid fingerprint report
- **THEN** the system emits a `finger` event containing `Owner`, `DeviceDigest`, `TokenDigest`, identity `Source`, scoped `Features`, and `Churn` count

### Requirement: Recovery telemetry preserves pre-recovery candidate and current feature pairs

The system SHALL record both the matched baseline `Candidate` features and the incoming `Current` features together with the newly issued `TokenDigest` whenever a device identity is recovered by fingerprint.

#### Scenario: Recovery followed by twin split links exact mismatched pair

- **WHEN** client B recovers device A's identity and is later split into a new device identity upon twin detection
- **THEN** the emitted `twin_split` event's `OldDeviceDigest` and `OldTokenDigest` match the prior `recover` event's `DeviceDigest` and `TokenDigest`, preserving `(Candidate, Current)` as the true cross-device pair
