# Offline Risk Pipeline Specification (Delta)

## MODIFIED Requirements

### Requirement: Offline risk trainer applies conservative ban/lift pairing and quarantines pre-ban history

The risk training pipeline SHALL deduplicate replayed events by idempotency key, resolve `decision`, `ban`, and `lift` events independent of arrival order, pair unlifted bans only with direct trigger snapshots (or strong-ID decisions within `TriggerWindow`), quarantine the surrounding `QuarantineWindow` from benign negatives, exclude immature or feedback-drop-tainted decisions when maturity/drop constraints are configured, cap per-entity clean-decision weight, support anchor-model L2 regularization with monotonic non-negative weights (`w >= 0`), and gate candidate models on either heuristic priors or an active incumbent model over an entity-disjoint holdout split.

#### Scenario: Duplicate ban or decision delivery does not inflate positive or negative counts

- **WHEN** `BuildRiskDataset` processes an event slice containing duplicate deliveries of the same `ban` and `decision` events
- **THEN** duplicate copies are deduplicated before trigger pairing and sample construction

#### Scenario: Entity-disjoint risk holdout split keeps all samples of an identifier on one side

- **WHEN** `SplitRiskDatasetByEntity` partitions a `RiskDataset` into training and validation subsets
- **THEN** every risk sample sharing the same primary entity identifier lands strictly in either the training set or the validation set without cross-split leakage
