// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"net/netip"
	"slices"
	"testing"

	"github.com/appvia/ipam/internal/document"
	"github.com/appvia/ipam/storage"
)

func seedRootRangeUpdateRegistry(t *testing.T, store storage.Storage, roots ...rootPoolRegistryEntry) {
	t.Helper()

	data, err := encodeRootPoolRegistry(rootPoolRegistry{
		SchemaVersion: document.SchemaVersionV2, RangeMigration: rootPoolRangeMigrationComplete, Roots: roots,
	})
	assertNoError(t, err)
	_, err = store.CreateIfAbsent(t.Context(), rootPoolRegistryKey, data)
	assertNoError(t, err)
}

func seedRootRangeState(t *testing.T, store storage.Storage, state reservationsDocument) {
	t.Helper()

	data, err := encodeAllocationsV4Document(state)
	assertNoError(t, err)
	_, err = store.CreateIfAbsent(t.Context(), allocationsKey(state.PoolID), data)
	assertNoError(t, err)
}

func readRootRangeState(t *testing.T, store storage.Storage, poolID string) reservationsDocument {
	t.Helper()

	data, _, err := store.Get(t.Context(), allocationsKey(poolID))
	assertNoError(t, err)
	state, err := decodeAllocationsDocument(data, poolID)
	assertNoError(t, err)

	return state
}

func testPrefixes(raw ...string) []netip.Prefix {
	prefixes := make([]netip.Prefix, len(raw))
	for index, value := range raw {
		prefixes[index] = netip.MustParsePrefix(value)
	}

	slices.SortFunc(prefixes, func(left, right netip.Prefix) int { return left.Addr().Compare(right.Addr()) })

	return prefixes
}

func rangesFromPrefixes(prefixes []netip.Prefix) []NamedRange {
	ranges := make([]NamedRange, len(prefixes))
	for index, prefix := range prefixes {
		name, err := DefaultRangeName(prefix)
		if err != nil {
			panic(err)
		}

		ranges[index] = NamedRange{Name: name, Request: RangeRequest{CIDR: prefix}}
	}

	return ranges
}

func findRootRegistryEntry(t *testing.T, registry rootPoolRegistry, poolID string) rootPoolRegistryEntry {
	t.Helper()

	for _, entry := range registry.Roots {
		if entry.PoolID == poolID {
			return entry
		}
	}

	t.Fatalf("registry entry %q not found", poolID)

	return rootPoolRegistryEntry{}
}
