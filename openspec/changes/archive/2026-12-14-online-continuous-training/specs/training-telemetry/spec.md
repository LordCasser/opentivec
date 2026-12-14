# Training Telemetry Specification (Delta)

## MODIFIED Requirements

### Requirement: Telemetry events record digested credential trajectories without raw secrets

The system SHALL emit structured JSON-serializable telemetry events (`finger`, `recover`, and `twin_split`) with an optional idempotency identifier (`ID`), scoped by `Owner` using truncated digests (`DeviceDigest` and `TokenDigest`), recording whether a `finger` observation occurred while the credential was under active recovery probation (`Probation`), and MUST NOT include raw cookies, raw tokens, or raw user identifiers.

#### Scenario: Finger report emits credential-scoped observation event with probation status

- **WHEN** a client submits a valid fingerprint report under an active recovery-probation credential
- **THEN** the system emits a `finger` event containing a non-empty `ID`, `Owner`, `DeviceDigest`, `TokenDigest`, identity `Source`, `Probation` set to `true`, scoped `Features`, and `Churn` count

#### Scenario: Post-probation or fresh finger report records non-probation status

- **WHEN** a client submits a valid fingerprint report under a fresh credential or a credential whose probation window expired without conflict
- **THEN** the emitted `finger` event records `Probation` as `false`

## ADDED Requirements

### Requirement: Non-blocking asynchronous telemetry channel prioritizes feedback and records loss intervals

The `telemetry` package SHALL provide a bounded non-blocking `ChannelSink` (and fan-out `MultiSink`) that never blocks `Engine` request handling when consumers lag, prioritizes supervision feedback events (`recover`, `twin_split`, `ban`, `lift`) ahead of high-volume observation events (`finger`, `decision`), and records per-kind drop counts plus bounded `[Start, End]` drop timestamps whenever events are discarded.

#### Scenario: Saturated consumer drops events without blocking caller and records drop window

- **WHEN** a `ChannelSink` buffer is full and `Emit` is called concurrently from request goroutines
- **THEN** `Emit` returns immediately without blocking, increments the per-kind dropped counter, and records the dropped event timestamp inside the corresponding observation or feedback loss interval
