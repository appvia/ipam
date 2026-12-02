// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"errors"
	"net/netip"
	"slices"
	"testing"

	"github.com/appvia/ipam/storage"
)

func assertOverlapConflict(t *testing.T, err error) {
	t.Helper()

	if !errors.Is(err, ErrConflict) {
		t.Fatalf("CreatePool() error = %v, want ErrConflict", err)
	}

	assertConflictReason(t, err, "overlap")

	if errors.Is(err, ErrInvalidCIDR) {
		t.Fatalf("overlap error = %v, unexpectedly matches ErrInvalidCIDR", err)
	}

	if conflictReason(err, "pool_exists") || conflictReason(err, "contention") {
		t.Fatalf("overlap error = %v, has unrelated conflict reason", err)
	}
}

func assertRootPoolAbsent(t *testing.T, store storage.Storage, poolID string) {
	t.Helper()

	for _, key := range []string{poolKey(poolID), reservationsKey(poolID), allocationsKey(poolID)} {
		if _, _, err := store.Get(t.Context(), key); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("storage %q error = %v, want ErrNotFound", key, err)
		}
	}
}

func assertRegistryPoolIDs(t *testing.T, store storage.Storage, want ...string) {
	t.Helper()

	registry := readRootRegistryForTest(t, store)

	got := make([]string, len(registry.Roots))
	for index, entry := range registry.Roots {
		got[index] = entry.PoolID
	}

	slices.Sort(want)

	if !slices.Equal(got, want) {
		t.Fatalf("registry pool IDs = %v, want %v", got, want)
	}
}

func assertUsableRootRegistryEntry(
	t *testing.T,
	store storage.Storage,
	poolID string,
	family int,
	cidrs []netip.Prefix,
) {
	t.Helper()

	documents, err := newTestClient(store).readPoolDocuments(t.Context(), poolID)
	assertNoError(t, err)

	if !documents.usable() {
		t.Fatalf("root %q is not usable", poolID)
	}

	registry := readRootRegistryForTest(t, store)
	for _, entry := range registry.Roots {
		if entry.PoolID != poolID {
			continue
		}

		if entry.Incarnation != documents.pool.Incarnation || entry.Family != family ||
			entry.State != rootPoolStateActive || !slices.Equal(entry.CIDRs, cidrs) {
			t.Fatalf("registry entry = %#v, want active usable root %#v", entry, documents.pool)
		}

		return
	}

	t.Fatalf("registry is missing root %q", poolID)
}

func readRootRegistryForTest(t *testing.T, store storage.Storage) rootPoolRegistry {
	t.Helper()

	data, _, err := store.Get(t.Context(), rootPoolRegistryKey)
	assertNoError(t, err)
	registry, err := decodeRootPoolRegistry(data)
	assertNoError(t, err)

	return registry
}

func seedLegacyRootPoolForTest(t *testing.T, store storage.Storage, pool Pool, incarnation string) {
	t.Helper()

	pool.Policy.Strategy = StrategyLowest
	poolData, err := encodePoolDocument(poolDocument{Pool: pool, Incarnation: incarnation})
	assertNoError(t, err)
	reservationsData, err := encodeReservationsDocument(reservationsDocument{
		PoolID: pool.ID, Incarnation: incarnation, Allocations: map[string]Allocation{},
	})
	assertNoError(t, err)

	_, err = store.CreateIfAbsent(t.Context(), poolKey(pool.ID), poolData)
	assertNoError(t, err)
	_, err = store.CreateIfAbsent(t.Context(), reservationsKey(pool.ID), reservationsData)
	assertNoError(t, err)
}
