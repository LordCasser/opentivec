# Offline Classifier Pipeline Specification

## Purpose

Separates immutable 7-class entity vector inference from offline supervised Softmax training over independent labeled datasets.

## Requirements

### Requirement: Read-only classifier validates EVec128 feature space and executes zero-allocation prediction

The `infer` package SHALL provide an immutable 7-class `Classifier` compiled from `ClassifierModel` JSON artifacts that validates the `evec128.v1` feature-space identifier and canonical `vec.EntityType` label layout, and performs `PredictLabel` with zero heap allocations.

#### Scenario: Default and serialized classifiers preserve prediction parity

- **WHEN** a `ClassifierModel` is saved to JSON and reloaded via `infer.LoadClassifier`
- **THEN** `PredictLabel` and `Predict` produce identical class labels and probabilities with zero heap allocations on `PredictLabel`

### Requirement: Offline classifier training consumes independent labeled observations or vectors with prior-anchored safety

The `train` package and `otv-train classifier` CLI SHALL train `infer.ClassifierModel` artifacts from JSONL labeled datasets containing either `collect.RequestObservation` metadata or pre-extracted `vec.EVec128` vectors, anchoring L2 regularization toward built-in domain priors and gating output on non-regressing accuracy.

#### Scenario: Training from pure RequestObservation JSONL adapts class boundary without live HTTP requests

- **WHEN** `otv-train classifier` runs on a labeled JSONL dataset of `collect.RequestObservation` records for a custom scanner signature
- **THEN** the exported `ClassifierModel` classifies that observation pattern as `scanner` while retaining built-in zero-shot accuracy on standard browser and bot classes

#### Scenario: A labeled record has no observation or a mis-sized vector

- **WHEN** a record supplies neither input or supplies a vector of a different dimension
- **THEN** the reader rejects the record and identifies the line before fitting a classifier
