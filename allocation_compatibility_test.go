// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/appvia/ipam/storage/memory"
)

func TestAllocateAC4KeepsNextAvailableAllocation(t *testing.T) {
	t.Parallel()

	client := newTestClient(memory.New())
	_, err := client.CreatePool(t.Context(), PoolSpec{
		ID: "prod",
		CIDRs: []netip.Prefix{
			netip.MustParsePrefix("192.0.2.0/24"),
			netip.MustParsePrefix("198.51.100.0/25"),
		},
		Policy: PoolPolicy{Strategy: StrategyBestFit},
	})
	assertNoError(t, err)

	allocation, err := client.Allocate(t.Context(), "prod", AllocationSpec{
		ID: testAllocationID, PrefixLength: 26,
	})
	assertNoError(t, err)

	want := netip.MustParsePrefix("198.51.100.0/26")
	if allocation.CIDR != want || allocation.Request != (Request{Kind: RequestNext, PrefixLength: 26}) {
		t.Fatalf("Allocate() = %#v, want best-fit %s next request", allocation, want)
	}
}

func TestAllocateAC5KeepsExplicitCanonicalRequest(t *testing.T) {
	t.Parallel()

	client := newTestClient(memory.New())
	mustCreatePool(t, client, "prod", "192.0.2.0/24")

	want := netip.MustParsePrefix("192.0.2.64/26")

	created, err := client.Allocate(t.Context(), "prod", AllocationSpec{
		ID: testAllocationID, CIDR: want,
	})
	assertNoError(t, err)

	stored, err := client.GetAllocation(t.Context(), "prod", testAllocationID)
	assertNoError(t, err)

	if created.CIDR != want || stored.CIDR != want ||
		stored.Request != (Request{Kind: RequestExplicit, CIDR: want}) {
		t.Fatalf("explicit allocation = %#v, stored = %#v, want canonical %s", created, stored, want)
	}
}

func TestAllocateAC6KeepsExplicitFullWidthMode(t *testing.T) {
	t.Parallel()

	client := newTestClient(memory.New())
	mustCreatePool(t, client, "prod", "0.0.0.0/0")

	want := netip.MustParsePrefix("0.0.0.0/0")

	allocation, err := client.Allocate(t.Context(), "prod", AllocationSpec{
		ID: testAllocationID, CIDR: want,
	})
	assertNoError(t, err)

	if allocation.CIDR != want || allocation.Request != (Request{Kind: RequestExplicit, CIDR: want}) {
		t.Fatalf("Allocate() = %#v, want explicit full-width request %s", allocation, want)
	}
}

func TestAllocateAC18UsesExistingFullWidthFailureRules(t *testing.T) {
	t.Parallel()

	t.Run("outside pool remains an invalid CIDR", func(t *testing.T) {
		client := newTestClient(memory.New())
		mustCreatePool(t, client, "prod", "192.0.2.0/24")

		_, err := client.Allocate(t.Context(), "prod", AllocationSpec{
			ID: testAllocationID, CIDR: netip.MustParsePrefix("0.0.0.0/0"),
		})
		if !errors.Is(err, ErrInvalidCIDR) || errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("Allocate() error = %v, want containment ErrInvalidCIDR", err)
		}
	})

	t.Run("conflict remains an overlap", func(t *testing.T) {
		client := newTestClient(memory.New())
		mustCreatePool(t, client, "prod", "0.0.0.0/0")

		fullWidth := netip.MustParsePrefix("0.0.0.0/0")

		_, err := client.Allocate(t.Context(), "prod", AllocationSpec{
			ID: testAllocationID, CIDR: fullWidth,
		})
		assertNoError(t, err)

		_, err = client.Allocate(t.Context(), "prod", AllocationSpec{
			ID: testAllocationID2, CIDR: fullWidth,
		})
		if !errors.Is(err, ErrConflict) {
			t.Fatalf("Allocate() conflict error = %v, want ErrConflict", err)
		}

		assertConflictReason(t, err, "overlap")
	})
}

func TestAllocateAC19CanonicalExplicitReplayIsIdempotent(t *testing.T) {
	t.Parallel()

	client := newTestClient(memory.New())
	mustCreatePool(t, client, "prod", "192.0.2.0/24")

	spec := AllocationSpec{
		ID: testAllocationID, CIDR: netip.MustParsePrefix("192.0.2.64/26"),
	}

	first, err := client.Allocate(t.Context(), "prod", spec)
	assertNoError(t, err)
	replayed, err := client.Allocate(t.Context(), "prod", spec)
	assertNoError(t, err)

	if !allocationsEqual(replayed, first) {
		t.Fatalf("Allocate() replay = %#v, want %#v", replayed, first)
	}

	allocations, err := client.ListAllocations(t.Context(), "prod")
	assertNoError(t, err)

	if len(allocations) != 1 {
		t.Fatalf("allocations after replay = %#v, want one", allocations)
	}
}

func TestAllocateAC20AcceptsCanonicalMappedIPv4(t *testing.T) {
	t.Parallel()

	client := newTestClient(memory.New())
	mustCreatePool(t, client, "prod", "192.0.2.0/24")

	allocation, err := client.Allocate(t.Context(), "prod", AllocationSpec{
		ID:   testAllocationID,
		CIDR: netip.MustParsePrefix("::ffff:192.0.2.64/122"),
	})
	assertNoError(t, err)

	want := netip.MustParsePrefix("192.0.2.64/26")
	if allocation.CIDR != want || allocation.Request.CIDR != want ||
		allocation.Request.Kind != RequestExplicit {
		t.Fatalf("Allocate() = %#v, want converted native IPv4 request %s", allocation, want)
	}

	stored, err := client.GetAllocation(t.Context(), "prod", testAllocationID)
	assertNoError(t, err)

	if stored.CIDR != want || stored.Request.CIDR != want || stored.Request.Kind != RequestExplicit {
		t.Fatalf("GetAllocation() = %#v, want stored native IPv4 request %s", stored, want)
	}
}
