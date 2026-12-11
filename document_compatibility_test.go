// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"net/netip"
	"testing"

	"github.com/appvia/ipam/storage/memory"
)

func TestAllocateAC13DoesNotChangeStoredReads(t *testing.T) {
	t.Parallel()

	store := memory.New()
	poolData := []byte(`{
  "schema_version": 1,
  "kind": "pool",
  "pool_id": "legacy",
  "incarnation": "0123456789abcdef0123456789abcdef",
  "family": 4,
  "cidrs": ["0.0.0.5/0"],
  "parent": null,
  "description": "legacy pool",
  "labels": {}
}`)
	reservationData := []byte(`{
  "schema_version": 1,
  "kind": "reservations",
  "pool_id": "legacy",
  "incarnation": "0123456789abcdef0123456789abcdef",
  "allocations": {
    "01900000-0000-7000-8000-000000000001": {
      "request": {"kind": "next", "prefix_length": 0},
      "cidr": "0.0.0.0/0",
      "description": "legacy whole-family request",
      "labels": {},
      "created_at": "2026-01-01T00:00:00Z"
    }
  }
}`)

	_, err := store.CreateIfAbsent(t.Context(), poolKey("legacy"), poolData)
	assertNoError(t, err)
	_, err = store.CreateIfAbsent(t.Context(), reservationsKey("legacy"), reservationData)
	assertNoError(t, err)

	client := newTestClient(store)
	pool, err := client.GetPool(t.Context(), "legacy")
	assertNoError(t, err)

	wantCIDR := netip.MustParsePrefix("0.0.0.0/0")
	if len(pool.CIDRs) != 1 || pool.CIDRs[0] != wantCIDR {
		t.Fatalf("GetPool() CIDRs = %v, want historically masked %s", pool.CIDRs, wantCIDR)
	}

	allocation, err := client.GetAllocation(t.Context(), "legacy", testAllocationID)
	assertNoError(t, err)

	if allocation.CIDR != wantCIDR ||
		allocation.Request != (Request{Kind: RequestNext, PrefixLength: 0}) {
		t.Fatalf("GetAllocation() = %#v, want historical next /0 representation", allocation)
	}
}
