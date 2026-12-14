# Request and Report Collection Specification

## Purpose

Decouples server-side HTTP/transport observation and browser probe report parsing from online identification and vector feature extraction so collection and vector encoding work independently of live HTTP runtimes.

## Requirements

### Requirement: Standalone collection distinguishes server request observations from browser probe reports

The `collect` package SHALL provide pure functions to extract normalized server-side request metadata (`ObserveRequest`) and parse browser collector reports (`ParseReport`) without requiring an `Engine` or `Store` instance.

#### Scenario: Finger and abnormal reports parse independently of online engine

- **WHEN** `ParseReport` processes a valid JSON `finger` or `abnormal` report using a `fingerprint.Profile` and scope string
- **THEN** it returns structured scoped `Features` with `RestoreToken` or a validated signal name and detail map without accessing storage

### Requirement: Entity vector extraction operates on pure observation structs without HTTP requests

The `vec` package SHALL extract `EVec64` and `EVec128` vectors from pure-data `collect` observation structs and entity state fields without requiring a `*http.Request` instance, preserving bit-exact Matryoshka prefix identity (`Extract128(in).To64() == Extract64(in)`).

#### Scenario: Offline vector extraction from deserialized observation

- **WHEN** `Extract64` and `Extract128` are invoked with a populated `collect.RequestObservation` and zero `*http.Request`
- **THEN** both functions return deterministic vectors where the leading 64 dimensions of `EVec128` equal `EVec64`
