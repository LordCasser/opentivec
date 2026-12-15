## Why

When a device ban gains a verified subject, both stores add a ban pointer but omit the subject's history. As soon as the pointer expires, the store can report the subject as clean and treat the next ban as a first offense.

## What Changes

- Count the first addition of each subject to an active ban through `PutBan` in the owner's seven-day history.
- Preserve the current ban level and existing members' history when extending the ban.
- Reject stale Redis writes that could count a subject twice, discard it during inheritance or leave its history behind after a lift.
- Verify expiry, escalation, repeated submissions and explicit lifts in both stores.

## Capabilities

### New Capabilities

- `ban-subject-history` covers the history recorded when a subject joins an active ban.

### Modified Capabilities

None.

## Impact

The memory and Redis stores reuse their existing counters and keys. Public signatures, request trust lookup and the remaining lifetime of inherited bans stay unchanged. Redis callers can receive a transaction conflict if the membership changes during an update.
