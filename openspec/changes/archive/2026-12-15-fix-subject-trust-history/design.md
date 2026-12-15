## Context

Both stores key history by owner, kind and digest. The engine currently prepends the owner to the subject only during the trust check. Active bans hide the mismatch because they return before that check.

## Goals / Non-Goals

Honor existing subject history without changing the allow decision, trust weights, device checks, ban lifetimes, or store APIs.

## Decisions

Use one private engine helper to construct the subject identifier from `IdentityDigest(secret, KindSubject, subject)`. Request identification, trust evaluation and account recovery share it. The store already receives scope separately. Changing the write path to include the owner in the digest would invalidate existing records and links.

## Risks / Trade-offs

A device ban could mask a missed subject lookup. Exercise a verified subject without a cookie, advance the clock past a short ban, then check history before and at the seven-day boundary. Advance the Redis test clock alongside the engine clock. Exercise manual lift separately because it clears history.
