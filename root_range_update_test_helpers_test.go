// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"sync"
	"testing"

	"github.com/appvia/ipam/internal/document"
	"github.com/appvia/ipam/storage"
)

type rootRangeUpdateFaultStore struct {
	storage.Storage
	poolID string

	mu             sync.Mutex
	faultKey       string
	faultLand      bool
	faultArmed     bool
	injected       bool
	stateRevisions []string
}

type rootRangeUpdatePreconditionStore struct {
	storage.Storage
	poolID    string
	statePuts int
}

type rootRangeUpdateUnreadableStore struct {
	storage.Storage
	poolID string
	armed  bool
}

func newRootRangeUpdateFaultStore(base storage.Storage, poolID string) *rootRangeUpdateFaultStore {
	return &rootRangeUpdateFaultStore{Storage: base, poolID: poolID}
}

func (store *rootRangeUpdatePreconditionStore) PutIfMatch(
	ctx context.Context, key string, data []byte, version storage.Version,
) (storage.Version, error) {
	if key == allocationsKey(store.poolID) {
		store.statePuts++

		return "", storage.ErrPreconditionFailed
	}

	return store.Storage.PutIfMatch(ctx, key, data, version)
}

func (store *rootRangeUpdateUnreadableStore) PutIfMatch(
	ctx context.Context, key string, data []byte, version storage.Version,
) (storage.Version, error) {
	if key == allocationsKey(store.poolID) {
		store.armed = true

		return "", storage.ErrUnknownOutcome
	}

	return store.Storage.PutIfMatch(ctx, key, data, version)
}

func (store *rootRangeUpdateUnreadableStore) Get(
	ctx context.Context, key string,
) ([]byte, storage.Version, error) {
	if store.armed && key == allocationsKey(store.poolID) {
		return nil, "", errors.New("synthetic range state read failure")
	}

	return store.Storage.Get(ctx, key)
}

func (store *rootRangeUpdateFaultStore) failNextPut(key string, land bool) {
	store.mu.Lock()
	defer store.mu.Unlock()

	store.faultKey = key
	store.faultLand = land
	store.faultArmed = true
}

func (store *rootRangeUpdateFaultStore) faultInjected() bool {
	store.mu.Lock()
	defer store.mu.Unlock()

	return store.injected
}

func (store *rootRangeUpdateFaultStore) stateRevisionWrites(revision string) int {
	store.mu.Lock()
	defer store.mu.Unlock()

	count := 0

	for _, observed := range store.stateRevisions {
		if observed == revision {
			count++
		}
	}

	return count
}

func (store *rootRangeUpdateFaultStore) stateWriteCount() int {
	store.mu.Lock()
	defer store.mu.Unlock()

	return len(store.stateRevisions)
}

func (store *rootRangeUpdateFaultStore) PutIfMatch(
	ctx context.Context, key string, data []byte, version storage.Version,
) (storage.Version, error) {
	store.mu.Lock()
	if key == allocationsKey(store.poolID) {
		state, err := decodeAllocationsDocument(data, store.poolID)
		if err != nil {
			store.mu.Unlock()

			return "", err
		}

		store.stateRevisions = append(store.stateRevisions, state.RangeRevision)
	}

	fault := store.faultArmed && key == store.faultKey

	land := store.faultLand
	if fault {
		store.faultArmed = false
		store.injected = true
	}
	store.mu.Unlock()

	if fault && !land {
		return "", storage.ErrUnknownOutcome
	}

	written, err := store.Storage.PutIfMatch(ctx, key, data, version)
	if err != nil {
		return "", err
	}

	if fault {
		return "", storage.ErrUnknownOutcome
	}

	return written, nil
}

func commitRootRangeUpdateState(
	t *testing.T, store storage.Storage, update rootPoolRangeUpdate,
) error {
	t.Helper()

	data, version, err := store.Get(t.Context(), allocationsKey(update.PoolID))
	assertNoError(t, err)
	state, err := decodeAllocationsDocument(data, update.PoolID)
	assertNoError(t, err)

	state.Ranges = rangesFromPrefixes(update.DestinationCIDRs)
	state.RangeRevision = update.UpdateID
	data, err = encodeAllocationsV4Document(state)
	assertNoError(t, err)
	_, err = store.PutIfMatch(t.Context(), allocationsKey(update.PoolID), data, version)

	return err
}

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
