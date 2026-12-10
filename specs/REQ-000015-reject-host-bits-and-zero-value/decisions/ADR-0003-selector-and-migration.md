# ADR-0003: Use zero to mean no selector and document caller migration

**Status**: Proposed for G3
**Trace**: FR-3, FR-4, FR-8, AC-3, AC-6, AC-8, AC-9, AC-15, AC-18, NFR-4.

## Context

The public request has a `netip.Prefix` and an `int` but no mode tag. A zero
integer has historically selected next `/0`, so an empty `AllocationSpec`
silently requested an entire address family. The spec requires an explicit mode,
while preserving a deliberate way to request all available address width.

The project uses Cobra `Changed` state to distinguish explicit CLI flags, but
the Go API reaches the library only as field values. A rule must therefore be
observable from the public struct without requiring the CLI and library to
interpret zero differently.

## Decision

Treat invalid `CIDR` plus `PrefixLength == 0` as no selected mode and return
`ErrInvalidArgument`. Every nonzero prefix length, including a negative or
otherwise out-of-range value, selects next-available mode; after shape
validation, the existing rules reject invalid selected lengths as
`ErrInvalidCIDR`. Represent deliberate full-family allocation by an explicit
canonical CIDR, `0.0.0.0/0` or `::/0`, which then follows the existing
containment, overlap and availability rules.

For the CLI, no mode flag fails the local exactly-one-flag check before the
client opens. Explicit `--prefix-length 0` satisfies that syntactic check but
produces an integer zero in `AllocationSpec`; the strict library boundary then
rejects it as omitted mode before any state access. The design therefore names
separate tests for no flags and explicit zero, both requiring exit status `2`,
a missing-mode diagnosis, no successful output and no storage activity.

Add one `[Unreleased]` breaking-change note to `CHANGELOG.md` saying host-bit
allocation requests and omitted modes fail, naming canonical resubmission and
explicit mode selection as migration actions and warning that the provider must
be released compatibly. Keep ordinary README examples unchanged because they
already select one mode and use canonical ranges.

## Alternatives considered

- Add an exported mode field: rejected because it would require every caller and
  example to migrate while an explicit `/0` already represents the same intent.
- Add a pointer or tri-state integer: rejected because it widens the public
  struct and CLI conversion without improving successful request representation.
- Keep zero as `/0` for direct Go and reject CLI omission: rejected because the
  approved contract requires library and CLI agreement (AC-8, AC-9).
- Silence the change until the provider release: rejected because callers need
  a documented breaking release and migration action (FR-8, NFR-4).

## Consequences

Callers relying on a zero-valued `AllocationSpec` must select a mode. Callers
intending `/0` change to an explicit canonical `/0`; no stored data migrates.
Selected invalid prefix lengths retain their established error category rather
than becoming missing-mode errors. Release coordination must keep the library,
CLI and dependent provider compatible even though the provider's own CIDR
validator already rejects host bits.
