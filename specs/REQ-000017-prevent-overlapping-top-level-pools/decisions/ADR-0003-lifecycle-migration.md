# ADR-0003: Preserve safety through lifecycle states and lazy migration

**Status**: Proposed for G3
**Trace**: FR-3, FR-7, FR-9..FR-11; AC-5, AC-9, AC-10, AC-15, AC-16.

## Context

Registry reservation and pool publication cannot be one object-storage
transaction, and root deletion cannot atomically remove a claim and both pool
documents. Processes may stop between steps. An older store may contain usable
roots with no registry. Doctor cannot distinguish every in-flight creator from
an interrupted one using only a read snapshot.

## Decision

Use `pending`, `active` and `deleting` entries. A creator reserves `pending`,
publishes matching documents and advances to `active`; ordinary failure rolls
back only an owned pending claim after proving its own documents are absent. A
deleter transitions an empty matching root to `deleting`, removes documents and
then removes the entry. Every state reserves its ranges.

When the registry key is absent during a root mutation, build the initial
document from all currently usable roots and atomically include the proposed
pending entry when applicable. Preserve pool documents and represent legacy
roots as `active`. A present malformed registry is never rebuilt or overwritten
automatically.

Doctor reports stable mismatches and legacy overlap as FAIL, and pending or
deleting uncertainty as WARN. It never removes state. A later exact create or
delete can finish only a transition for which it can prove the matching own
incarnation and documents.

## Alternatives considered

- Active-only entries were rejected because an interrupted publication looks
  complete and cannot safely be distinguished during recovery.
- Time-based claim expiry was rejected because clock skew and duration would add
  a non-CAS correctness dependency and could release a live creator's range.
- Automatic doctor repair was rejected because a cleanup read can race a creator
  that has not yet published.
- Mandatory store migration was rejected because FR-11 permits preserving
  existing roots and the product has no external store migration command.

## Consequences

Crashes favor temporary false contention over duplicate address use. Operators
must inspect doctor warnings and apply a reviewed manual recovery process when
state is genuinely abandoned; automatic repair is outside this requirement.
Legacy bootstrap preserves existing overlapping roots, which remain diagnostic
failures. All concurrent writers must participate in registry behavior during
rollout because older clients cannot honour an object they do not read.
