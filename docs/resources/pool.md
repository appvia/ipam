# Pool CIDR rules

Pool IDs identify one single-family set of disjoint CIDRs. A pool created from
explicit CIDRs without a parent is a root pool; a child pool is carved out of
its parent's existing address space.

## Root pools

A root create is rejected when any canonical CIDR in the proposed pool
intersects any canonical CIDR in another root pool of the same address family
in the same store. Equal, enclosing, contained and partially intersecting
ranges are all intersections. If one CIDR conflicts, the entire proposed root
is rejected and does not become usable.

The rule is deliberately narrow:

- Adjacent ranges with no shared address are independent and can be created.
- IPv4 and IPv6 ranges are independent, even in the same store.
- Root ranges in different stores are independent.
- Child pools continue to use the parent allocation and pool lifecycle rules;
  the root-overlap check does not add a new child-pool coordination rule.
- Existing CIDR canonicalisation and pool lifecycle rules decide which ranges
  and incarnations participate in the check.

For example, roots `192.0.2.0/24` and `198.51.100.0/24` are disjoint and may
coexist in one store. A second IPv4 root containing `192.0.2.128/25` intersects
the first and is rejected. An IPv6 root containing `2001:db8:1::/48` is not
compared with either IPv4 range.

## Stored coordination state

The client maintains the internal document
`pools/.root-registry.json` below the backend prefix. The registry records root
pool identifiers, incarnations, address families, canonical CIDR lists and
lifecycle states so separate callers reserve overlapping root ranges while a
create or delete is in progress. The pending, active and deleting states all
reserve their ranges; completed removal releases the reservation.

The leading-dot registry name is reserved and is not a valid pool ID, so it is
not returned as an ordinary pool. Clients without root mutation access can read
pool and allocation-state documents without receiving registry metadata through
the normal `Pool` API. Do not create or edit the registry directly; use pool
create and delete operations, which update it with conditional writes.

The registry coordinates only roots in one store and one address family. It is
not evidence that different stores, different address families or child-pool
hierarchies are coordinated with one another.

## Diagnosis

`ipam doctor` compares usable root pools and the registry without changing them.
Its `root-overlap` check reports pre-existing overlap between usable roots of the
same address family, including enough pool information to identify both sides.
Its `root-registry` check reports missing, invalid or inconsistent coordination
state; pending or deleting entries are reported as warnings because a snapshot
cannot distinguish an in-progress transition from an interrupted one.

These root diagnostics never create, replace, delete or repair data. They
identify legacy overlap and consistency problems for operator action; repairing
stored pools or registry state is intentionally out of scope. Doctor's separate
write probe has its own documented consent and risk boundaries and is not part
of the root-overlap or root-registry checks.

See the [storage layout](../../README.md#storage-layout) and
[doctor checks](../../README.md#ipam-doctor) for the other objects and
diagnostics in a store.
