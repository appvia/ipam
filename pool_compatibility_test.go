// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"net/netip"
	"testing"

	"github.com/appvia/ipam/storage/memory"
)

func TestPoolCreateAC14StillMasksHostBits(t *testing.T) {
	t.Parallel()

	client := newTestClient(memory.New())
	created, err := client.CreatePool(t.Context(), PoolSpec{
		ID: "prod", CIDRs: []netip.Prefix{netip.MustParsePrefix("192.0.2.129/24")},
	})
	assertNoError(t, err)

	want := netip.MustParsePrefix("192.0.2.0/24")
	if len(created.CIDRs) != 1 || created.CIDRs[0] != want {
		t.Fatalf("CreatePool() CIDRs = %v, want %s", created.CIDRs, want)
	}
}

func TestCreatePoolAC14ChildCarveOutAndReplayStillUseCanonicalRequest(t *testing.T) {
	t.Parallel()

	client := newTestClient(memory.New())
	mustCreatePool(t, client, "parent", "192.0.2.0/24")

	spec := PoolSpec{
		ID: "child", ParentPool: "parent",
		Request: Request{
			Kind: RequestExplicit, CIDR: netip.MustParsePrefix("192.0.2.65/26"),
		},
	}

	first, err := client.CreatePool(t.Context(), spec)
	assertNoError(t, err)
	replayed, err := client.CreatePool(t.Context(), spec)
	assertNoError(t, err)

	want := netip.MustParsePrefix("192.0.2.64/26")
	if len(first.CIDRs) != 1 || first.CIDRs[0] != want || !poolsEqual(replayed, first) {
		t.Fatalf("child create/replay = %#v then %#v, want canonical %s", first, replayed, want)
	}

	allocations, err := client.ListAllocations(t.Context(), "parent")
	assertNoError(t, err)

	if len(allocations) != 1 || allocations[0].CIDR != want {
		t.Fatalf("parent carve-outs = %#v, want one canonical %s", allocations, want)
	}
}
