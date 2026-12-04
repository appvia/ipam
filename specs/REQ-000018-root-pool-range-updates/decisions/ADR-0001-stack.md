# ADR-0001: Retain Go, Cobra, CAS storage and the Framework provider

**Status**: Proposed for G3
**Trace**: AC-1..AC-52; constitution III.

> **Amended by D1 (`clarifications.md`)**: this Requirement implements only the
> `appvia/ipam` part. The provider part of the decision below is carried by a
> follow-up Requirement, [appvia/terraform-provider-ipam#31](https://github.com/appvia/terraform-provider-ipam/issues/31).

## Context

`appvia/ipam` is a Go 1.27.3 library and Cobra CLI with a CAS-only object-storage
abstraction. `appvia/terraform-provider-ipam` is a separate Go/framework
provider that already consumes the published library and centralises resource
mapping and diagnostics. Both repositories pin tools and have unit/race or
provider acceptance/CLI/E2E paths for their public behavior. The approved
requirement spans all three surfaces.

## Decision

Implement the storage, range API, migration and CLI in `appvia/ipam`. Implement
Terraform map/state/plan behavior in `appvia/terraform-provider-ipam` against
the published new library module. Add no runtime dependency or service. Keep
existing exact tool and language pins, `go.mod`/`go.sum`, storage backends and
CI. Use `make build`, `make test`, `make lint` in the library; `make build`,
`make test`, `make testacc`, `make lint`, `make docs` in the provider; and the
existing cross-repository E2E script for integration.

The `ac-test-mapping` skill is used in later delivery. No separate Go skill is
present, so the commands above are the explicit evidence contract.

## Alternatives considered

- A server or database would introduce availability, identity and deployment
  work while duplicating storage CAS guarantees.
- Implementing provider semantics independently of the library would permit
  different validation and error outcomes on the same named set.
- A second coordination library adds a dependency and cannot remove the need
  to linearise range and allocation use.

## Consequences

The implementation crosses two existing repositories and their release
boundary. The library release is the provider dependency; the controlled rollout
therefore orders library/CLI first or together, then the matching provider.
Existing backend and CLI conventions remain. Any future stack/tool change needs
a separate design and constitution check.
