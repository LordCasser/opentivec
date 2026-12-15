## Context

Both stores keep an entity's identifiers longer than some individual ban pointers. The same owner-scoped counter supplies recent history and determines the level of a future ban.

## Goals / Non-Goals

Change the history of subjects first added through `PutBan`, including those supplied through account links. Device inheritance still copies only the remaining ban. History for other identifier kinds and the initial ban policy stay unchanged.

## Decisions

Use the distinct additions from the entity's identifier merge. Comparing the kind and digest ignores changes in labels, link status or TTL. A pointer alone can expire before the entity. Incrementing every input would count repeated submissions as new offenses.

Reuse the existing seven-day counter and start its window on addition. Apply the entity's established level to the extension. Only a future independent ban uses the updated count for escalation.

Memory already serializes updates under the store lock. In Redis, two writers can both read the same members and then increment the same counter. Watch the entity and compare the stored members with the original read before committing. Extend, inherit and lift all use this check because each can overwrite or delete the member list. A stale operation returns `redis.TxFailedErr`. A failed read or undecodable member list cannot establish who is new, so the operation returns the error.

## Risks / Trade-offs

The original time of an unrecorded addition cannot be reconstructed. Apply the fix to new additions without backfilling historical records.

Standalone Redis commits the extension and its history together. Cluster hash tags place the entity, pointers and counters in different slots. Check the entity in a single-slot transaction and publish references after it succeeds. An interruption between those writes can leave partial state. The store returns write errors and provides no automatic reconciliation across slots.
