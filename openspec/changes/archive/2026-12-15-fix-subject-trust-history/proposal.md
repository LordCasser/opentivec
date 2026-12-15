## Why

A verified account can regain trust as soon as a short ban expires, even though the store still reports recent ban history. The trust lookup hashes an owner-prefixed subject while the ban and account-link paths hash the subject alone.

## What Changes

- Use one engine helper for the verified subject identifier in request evaluation, account recovery and trust history.
- Preserve the existing store keys and owner boundaries. During the remaining history window, allow a request with no active ban but withhold positive trust.
- Test the complete ban and trust lifecycle with both store implementations.

## Capabilities

### New Capabilities

- `subject-trust-history` covers consistent verified subject identity and owner-scoped trust after a ban.

### Modified Capabilities

None.

## Impact

Only online subject history lookup changes. Public interfaces, existing records, telemetry, training data and model formats remain unchanged.
