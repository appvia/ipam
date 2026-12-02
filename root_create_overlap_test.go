// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"bytes"
	"fmt"
	"net/netip"
	"slices"
	"testing"

	"github.com/appvia/ipam/storage"
	"github.com/appvia/ipam/storage/memory"
)

func TestCreateRootPoolAC1AC2AC6AC7AC8AllowsIndependentRanges(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		first  string
		second string
	}{
		{name: "AC-1 first root", first: "10.0.0.0/16"},
		{name: "AC-2 disjoint same family", first: "10.0.0.0/16", second: "10.1.0.0/16"},
		{name: "AC-7 other family", first: "10.0.0.0/16", second: "2001:db8::/48"},
		{name: "AC-8 adjacent", first: "10.0.0.0/16", second: "10.1.0.0/16"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			store := memory.New()
			client := newTestClient(store)
			first := mustCreatePool(t, client, "first", test.first)
			assertUsableRootRegistryEntry(t, store, first.ID, first.Family, first.CIDRs)

			if test.second == "" {
				return
			}

			second := mustCreatePool(t, client, "second", test.second)
			assertUsableRootRegistryEntry(t, store, second.ID, second.Family, second.CIDRs)
		})
	}

	t.Run("AC-6 same range in different stores", func(t *testing.T) {
		t.Parallel()

		for _, store := range []storage.Storage{memory.New(), memory.New()} {
			created := mustCreatePool(t, newTestClient(store), "root", "10.0.0.0/16")
			assertUsableRootRegistryEntry(t, store, created.ID, created.Family, created.CIDRs)
		}
	})

	t.Run("child does not reserve a registry entry", func(t *testing.T) {
		t.Parallel()

		store := memory.New()
		client := newTestClient(store)
		mustCreatePool(t, client, "parent", "10.0.0.0/16")

		child, err := client.CreatePool(t.Context(), PoolSpec{
			ID:         "child",
			ParentPool: "parent",
			Request:    Request{PrefixLength: 24},
		})
		assertNoError(t, err)

		if child.Parent == nil || child.Parent.PoolID != "parent" {
			t.Fatalf("child parent = %#v, want parent", child.Parent)
		}

		registry := readRootRegistryForTest(t, store)
		if len(registry.Roots) != 1 || registry.Roots[0].PoolID != "parent" {
			t.Fatalf("registry roots = %#v, want only parent", registry.Roots)
		}
	})

	t.Run("exact idempotent create replaces no documents", func(t *testing.T) {
		t.Parallel()

		base := memory.New()
		client := newTestClient(base)
		original := mustCreatePool(t, client, "root", "10.0.0.9/24")
		recorder := &recordingStore{Storage: base}

		second, err := newTestClient(recorder).CreatePool(t.Context(), PoolSpec{
			ID:    "root",
			CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.1/24")},
		})
		assertNoError(t, err)

		if !poolsEqual(original, second) {
			t.Fatalf("second create = %#v, want %#v", second, original)
		}

		if writes := recorder.writeKeys(); len(writes) != 0 {
			t.Fatalf("exact idempotent create wrote %v", writes)
		}
	})
}

func TestCreateRootPoolAC3AC4RejectsCanonicalIntersections(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		existing string
		proposal string
	}{
		{name: "AC-3 IPv4 equal", existing: "10.0.0.0/16", proposal: "10.0.0.0/16"},
		{name: "AC-3 IPv4 containing", existing: "10.0.0.0/16", proposal: "10.0.0.0/8"},
		{name: "AC-3 IPv4 contained", existing: "10.0.0.0/16", proposal: "10.0.1.0/24"},
		{name: "AC-3 IPv4 partial proposal", existing: "10.0.0.0/16", proposal: "10.0.0.128/25"},
		{name: "AC-4 IPv6 equal", existing: "2001:db8::/48", proposal: "2001:db8::/48"},
		{name: "AC-4 IPv6 containing", existing: "2001:db8:0:1::/64", proposal: "2001:db8::/48"},
		{name: "AC-4 IPv6 contained", existing: "2001:db8::/48", proposal: "2001:db8:0:1::/64"},
		{name: "AC-4 IPv6 partial proposal", existing: "2001:db8::/48", proposal: "2001:db8:0:1::/64"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			store := memory.New()
			client := newTestClient(store)
			mustCreatePool(t, client, "existing", test.existing)

			_, err := client.CreatePool(t.Context(), PoolSpec{
				ID:    "proposal",
				CIDRs: []netip.Prefix{netip.MustParsePrefix(test.proposal)},
			})
			assertOverlapConflict(t, err)
			assertRootPoolAbsent(t, store, "proposal")
			assertRegistryPoolIDs(t, store, "existing")
		})
	}
}

func TestCreateRootPoolAC13RejectsWholeMultiCIDRProposal(t *testing.T) {
	t.Parallel()

	store := memory.New()
	client := newTestClient(store)
	mustCreatePool(t, client, "existing", "10.0.0.0/16")

	_, err := client.CreatePool(t.Context(), PoolSpec{
		ID: "proposal",
		CIDRs: []netip.Prefix{
			netip.MustParsePrefix("192.0.2.0/24"),
			netip.MustParsePrefix("10.0.1.0/24"),
			netip.MustParsePrefix("198.51.100.0/24"),
		},
	})
	assertOverlapConflict(t, err)
	assertRootPoolAbsent(t, store, "proposal")
	assertRegistryPoolIDs(t, store, "existing")
}

func TestCreateRootPoolAC14CanonicalisesExistingNoncanonicalInput(t *testing.T) {
	t.Parallel()

	store := memory.New()
	client := newTestClient(store)
	existing, err := client.CreatePool(t.Context(), PoolSpec{
		ID:    "existing",
		CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.99/24")},
	})
	assertNoError(t, err)

	if existing.CIDRs[0] != netip.MustParsePrefix("10.0.0.0/24") {
		t.Fatalf("existing canonical CIDR = %s", existing.CIDRs[0])
	}

	_, err = client.CreatePool(t.Context(), PoolSpec{
		ID:    "proposal",
		CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.7/25")},
	})
	assertOverlapConflict(t, err)
	assertRootPoolAbsent(t, store, "proposal")
}

func TestCreateRootPoolAC12PreservesOverlapClassificationFor100Trials(t *testing.T) {
	t.Parallel()

	for trial := range 100 {
		store := memory.New()
		client := newTestClient(store)
		mustCreatePool(t, client, "existing", "10.20.0.0/16")

		_, err := client.CreatePool(t.Context(), PoolSpec{
			ID:    fmt.Sprintf("proposal-%d", trial),
			CIDRs: []netip.Prefix{netip.MustParsePrefix(fmt.Sprintf("10.20.%d.0/24", trial%256))},
		})
		assertOverlapConflict(t, err)
		assertRootPoolAbsent(t, store, fmt.Sprintf("proposal-%d", trial))
	}
}

func TestCreateRootPoolAC16BootstrapsLegacyUsableRoots(t *testing.T) {
	t.Parallel()

	store := memory.New()
	legacy := []Pool{
		{ID: "legacy-a", Family: 4, CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/16")}},
		{ID: "legacy-b", Family: 4, CIDRs: []netip.Prefix{netip.MustParsePrefix("10.1.0.0/16")}},
		{ID: "legacy-v6", Family: 6, CIDRs: []netip.Prefix{netip.MustParsePrefix("2001:db8::/48")}},
	}

	originals := make(map[string][]byte, len(legacy))
	for index, pool := range legacy {
		seedLegacyRootPoolForTest(t, store, pool, fmt.Sprintf("%032x", index+1))
		data, _, err := store.Get(t.Context(), poolKey(pool.ID))
		assertNoError(t, err)

		originals[pool.ID] = bytes.Clone(data)
	}

	recorder := &recordingStore{Storage: store}
	created := mustCreatePool(t, newTestClient(recorder), "new-root", "192.0.2.0/24")
	assertRegistryPoolIDs(t, store, "legacy-a", "legacy-b", "legacy-v6", "new-root")
	assertUsableRootRegistryEntry(t, store, created.ID, created.Family, created.CIDRs)

	for _, pool := range legacy {
		data, _, err := store.Get(t.Context(), poolKey(pool.ID))
		assertNoError(t, err)

		if !bytes.Equal(data, originals[pool.ID]) {
			t.Fatalf("legacy pool %q bytes changed", pool.ID)
		}

		if writes := recorder.writeKeys(); slices.Contains(writes, poolKey(pool.ID)) ||
			slices.Contains(writes, reservationsKey(pool.ID)) || slices.Contains(writes, allocationsKey(pool.ID)) {
			t.Fatalf("legacy pool %q was rewritten: %v", pool.ID, writes)
		}
	}

	_, err := newTestClient(store).CreatePool(t.Context(), PoolSpec{
		ID:    "later-overlap",
		CIDRs: []netip.Prefix{netip.MustParsePrefix("10.1.1.0/24")},
	})
	assertOverlapConflict(t, err)
	assertRootPoolAbsent(t, store, "later-overlap")
}
