# Spec Delta

## ADDED Requirements

### Requirement: Telemetry captures point-in-time risk decisions, bans, and explicit lift reasons without raw identifiers

The system SHALL support `decision`, `ban`, and `lift` telemetry events containing digested identifiers, point-in-time `RiskFeatures`, ban `Scope`/`EntityID`, and explicit `FalsePositive` lift classification, and MUST NOT persist raw IP addresses, raw tokens, or raw user identifiers.

#### Scenario: Routine operational lift records non-false-positive status

- **WHEN** an operator calls `LiftEntity` without marking the lift as a confirmed false positive
- **THEN** the emitted `lift` event sets `FalsePositive` to `false` so offline training does not mislabel the lifted ban as benign behavior

#### Scenario: Confirmed false-positive lift records corrective flag

- **WHEN** an operator calls `LiftEntityWithReason` with `falsePositive` set to `true`
- **THEN** the emitted `lift` event sets `FalsePositive` to `true` and records the lift `Scope`, `EntityID`, and `Reason`
