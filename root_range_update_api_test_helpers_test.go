// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/appvia/ipam/storage"
	"github.com/appvia/ipam/storage/memory"
)

type rootRangeUpdateFixture struct {
	store  storage.Storage
	client *Client
	root   Pool
	child  Pool
}

func newRootRangeUpdateFixture(t *testing.T, family int) rootRangeUpdateFixture {
	t.Helper()

	store := memory.New()
	client := newTestClient(store)
	rootCIDR := netip.MustParsePrefix("10.0.0.0/16")
	secondaryCIDR := netip.MustParsePrefix("192.0.2.0/24")
	allocationCIDR := netip.MustParsePrefix("10.0.1.0/24")

	childCIDR := netip.MustParsePrefix("10.0.2.0/24")
	if family == 6 {
		rootCIDR = netip.MustParsePrefix("2001:db8:1::/48")
		secondaryCIDR = netip.MustParsePrefix("2001:db8:2::/48")
		allocationCIDR = netip.MustParsePrefix("2001:db8:1:1::/64")
		childCIDR = netip.MustParsePrefix("2001:db8:1:2::/64")
	}

	root, err := client.CreatePool(t.Context(), PoolSpec{
		ID: "root", CIDRs: []netip.Prefix{rootCIDR, secondaryCIDR},
		Description: "synthetic root", Labels: map[string]string{"environment": "test"},
		Policy: PoolPolicy{Strategy: StrategyBestFit, Cooldown: Cooldown{Mode: CooldownStrict, Duration: time.Hour}},
	})
	assertNoError(t, err)

	_, err = client.Allocate(t.Context(), root.ID, AllocationSpec{
		ID: testAllocationID, CIDR: allocationCIDR, Description: "synthetic allocation",
		Labels: map[string]string{"owner": "test"},
	})
	assertNoError(t, err)

	child, err := client.CreatePool(t.Context(), PoolSpec{
		ID: "child", ParentPool: root.ID,
		Request: Request{Kind: RequestExplicit, CIDR: childCIDR},
		Policy:  PoolPolicy{Strategy: StrategyLowest},
	})
	assertNoError(t, err)
	_, err = client.Allocate(t.Context(), child.ID, AllocationSpec{
		ID: testAllocationID2, PrefixLength: childCIDR.Bits() + 2,
		Description: "synthetic child allocation", Labels: map[string]string{"owner": "test"},
	})
	assertNoError(t, err)

	_, err = client.MigrateRanges(t.Context())
	assertNoError(t, err)
	root, err = client.GetPool(t.Context(), root.ID)
	assertNoError(t, err)
	child, err = client.GetPool(t.Context(), child.ID)
	assertNoError(t, err)

	return rootRangeUpdateFixture{store: store, client: client, root: root, child: child}
}

func namedRange(name, cidr string) NamedRange {
	return NamedRange{Name: name, Request: RangeRequest{CIDR: netip.MustParsePrefix(cidr)}}
}

func withoutRangeCIDR(ranges []NamedRange, cidr string) []NamedRange {
	target := netip.MustParsePrefix(cidr)

	result := make([]NamedRange, 0, len(ranges)-1)
	for _, entry := range ranges {
		if entry.Request.CIDR != target {
			result = append(result, entry)
		}
	}

	return result
}

func replaceRangeCIDR(ranges []NamedRange, cidr string, replacement NamedRange) []NamedRange {
	target := netip.MustParsePrefix(cidr)

	result := slices.Clone(ranges)
	for index := range result {
		if result[index].Request.CIDR == target {
			result[index] = replacement

			return result
		}
	}

	return result
}
