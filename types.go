// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"net/netip"
	"time"
)

// RequestKind identifies how an allocation CIDR was selected.
type RequestKind string

const (
	// RequestNext selects the next CIDR with PrefixLength using the pool's
	// allocation strategy.
	RequestNext RequestKind = "next"
	// RequestExplicit requests the exact CIDR.
	RequestExplicit RequestKind = "explicit"
)

// AllocationStrategy selects where a RequestNext allocation is placed.
type AllocationStrategy string

const (
	// StrategyDefault leaves the strategy unset: CreatePool resolves it to
	// StrategyBestFit, and a CreatePool re-run accepts any stored strategy.
	StrategyDefault AllocationStrategy = ""
	// StrategyLowest places allocations at the lowest available address.
	StrategyLowest AllocationStrategy = "lowest"
	// StrategyBestFit places allocations in the smallest free block that fits.
	StrategyBestFit AllocationStrategy = "best-fit"
)

// CooldownMode selects how recently released CIDRs are treated.
type CooldownMode string

const (
	// CooldownNone reuses released CIDRs immediately.
	CooldownNone CooldownMode = ""
	// CooldownStrict never returns a RequestNext CIDR overlapping an unexpired
	// release. Explicit CIDR requests bypass cooldown, including strict mode.
	CooldownStrict CooldownMode = "strict"
	// CooldownFitAware avoids cooling ranges only when an equally tight block exists.
	CooldownFitAware CooldownMode = "fit-aware"
)

// Cooldown configures how long released CIDRs are held back for RequestNext.
// Explicit CIDR requests bypass cooldown in every mode, including strict,
// while still requiring containment and no overlap with live allocations.
// Mode is CooldownNone exactly when Duration is zero; otherwise Duration is
// a whole number of seconds between 1s and 8760h.
type Cooldown struct {
	Mode     CooldownMode
	Duration time.Duration
}

// PoolPolicy is a pool's allocation strategy and cooldown.
type PoolPolicy struct {
	Strategy AllocationStrategy
	Cooldown Cooldown
}

// ParentRef identifies the allocation that carves a child pool from its parent.
type ParentRef struct {
	PoolID       string
	AllocationID string
}

// RangeRequest selects either an explicit CIDR or a future allocated prefix
// length. The two fields are mutually exclusive.
type RangeRequest struct {
	CIDR         netip.Prefix
	PrefixLength int
}

// NamedRange is one stable, named entry in a pool's range set.
type NamedRange struct {
	Name    string
	Request RangeRequest
}

// Pool describes one single-family collection of disjoint CIDRs.
type Pool struct {
	ID     string
	Family int
	Ranges []NamedRange
	// CIDRs is the compatibility view derived from explicit Ranges.
	CIDRs       []netip.Prefix
	Parent      *ParentRef
	Description string
	Labels      map[string]string
	// Policy is always concrete on pools returned by the client.
	Policy PoolPolicy
}

// Request records how an allocation was requested.
type Request struct {
	Kind         RequestKind
	PrefixLength int
	CIDR         netip.Prefix
}

// Allocation is one CIDR assigned from a pool.
type Allocation struct {
	ID          string
	PoolID      string
	Request     Request
	CIDR        netip.Prefix
	Description string
	Labels      map[string]string
	// RequesterRef is immutable for the allocation's lifetime.
	RequesterRef string
	// CreatedAt is when the allocation was first stored, in UTC. Replaying its ID keeps it.
	CreatedAt time.Time
}

type poolDocument struct {
	Pool
	Incarnation   string
	SchemaVersion int
	// MigrationCIDRs is frozen migration evidence on a v3 marker, never the
	// authoritative public range view.
	MigrationCIDRs []netip.Prefix
}

type reservationsDocument struct {
	PoolID        string
	Incarnation   string
	SchemaVersion int
	Ranges        []NamedRange
	RangeRevision string
	Allocations   map[string]Allocation
	Cooldown      Cooldown
	// Released maps released CIDRs to the expiry of their cooldown.
	Released map[netip.Prefix]time.Time
}
