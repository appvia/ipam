// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/appvia/ipam/storage"
	"github.com/appvia/ipam/storage/memory"
)

func TestCreateRootPoolReservesBeforePublishingDocuments(t *testing.T) {
	t.Parallel()

	store := &recordingStore{Storage: memory.New()}
	client := newTestClient(store)
	_, err := client.CreatePool(t.Context(), PoolSpec{
		ID:    "root",
		CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/16")},
	})
	assertNoError(t, err)

	want := []string{
		rootPoolRegistryKey,
		reservationsKey("root"),
		poolKey("root"),
		rootPoolRegistryKey,
	}

	writes := store.writeKeys()
	if durableWrites := withoutPoolCreateFenceWrites(writes); !slices.Equal(durableWrites, want) {
		t.Fatalf("CreatePool() writes = %v, want %v", durableWrites, want)
	}

	if len(writes) != len(want)+2 {
		t.Fatalf("CreatePool() fence writes = %v", writes)
	}
}

func withoutPoolCreateFenceWrites(writes []string) []string {
	filtered := make([]string, 0, len(writes))
	for _, write := range writes {
		if !strings.HasPrefix(write, poolCreateFencesPrefix) {
			filtered = append(filtered, write)
		}
	}

	return filtered
}

func TestCreateRootPoolDoesNotReplacePresentInvalidRegistry(t *testing.T) {
	t.Parallel()

	base := memory.New()
	invalid := []byte(`{"schema_version":1,"kind":"root_pool_registry","roots":[{"pool_id":"broken"}]}`)
	_, err := base.CreateIfAbsent(t.Context(), rootPoolRegistryKey, invalid)
	assertNoError(t, err)

	recorder := &recordingStore{Storage: base}

	_, err = newTestClient(recorder).CreatePool(t.Context(), PoolSpec{
		ID:    "root",
		CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/16")},
	})
	if err == nil {
		t.Fatal("CreatePool() error = nil, want invalid registry error")
	}

	assertRootPoolAbsent(t, base, "root")
	stored, _, getErr := base.Get(t.Context(), rootPoolRegistryKey)
	assertNoError(t, getErr)

	if !bytes.Equal(stored, invalid) {
		t.Fatalf("invalid registry bytes changed:\nwant:\n%s\ngot:\n%s", invalid, stored)
	}

	if writes := recorder.writeKeys(); len(writes) != 0 {
		t.Fatalf("CreatePool() overwrote invalid registry or wrote documents: %v", writes)
	}
}

func TestCreateRootPoolBootstrapsExactLegacyIdempotentCreate(t *testing.T) {
	t.Parallel()

	base := memory.New()
	legacy := Pool{
		ID:     "legacy",
		Family: 4,
		CIDRs:  []netip.Prefix{netip.MustParsePrefix("10.0.0.0/16")},
	}
	seedLegacyRootPoolForTest(t, base, legacy, "11111111111111111111111111111111")
	poolBytes, _, err := base.Get(t.Context(), poolKey(legacy.ID))
	assertNoError(t, err)

	recorder := &recordingStore{Storage: base}

	created, err := newTestClient(recorder).CreatePool(t.Context(), PoolSpec{
		ID:    legacy.ID,
		CIDRs: legacy.CIDRs,
	})
	assertNoError(t, err)
	assertUsableRootRegistryEntry(t, base, created.ID, created.Family, created.CIDRs)

	after, _, err := base.Get(t.Context(), poolKey(legacy.ID))
	assertNoError(t, err)

	if !bytes.Equal(after, poolBytes) {
		t.Fatal("exact legacy create changed the pool document")
	}

	if writes := recorder.writeKeys(); !slices.Equal(writes, []string{rootPoolRegistryKey}) {
		t.Fatalf("exact legacy create writes = %v, want registry bootstrap only", writes)
	}
}

func TestDeleteRootPoolRetriesFailedRegistryCleanup(t *testing.T) {
	t.Parallel()

	base := memory.New()
	mustCreatePool(t, newTestClient(base), "root", "10.0.0.0/16")
	failing := &failSecondRootRegistryPutStore{Storage: base, err: errors.New("registry cleanup failed")}

	err := newTestClient(failing).DeletePool(t.Context(), "root")
	if !errors.Is(err, failing.err) {
		t.Fatalf("DeletePool() error = %v, want injected cleanup error", err)
	}

	assertRootPoolAbsent(t, base, "root")

	registry := readRootRegistryForTest(t, base)
	if len(registry.Roots) != 1 || registry.Roots[0].State != rootPoolStateDeleting {
		t.Fatalf("registry after failed cleanup = %#v, want deleting root", registry)
	}

	assertNoError(t, newTestClient(base).DeletePool(t.Context(), "root"))

	if roots := readRootRegistryForTest(t, base).Roots; len(roots) != 0 {
		t.Fatalf("registry roots after retry = %#v, want none", roots)
	}
}

func TestDeleteRootPoolAC15CoordinatesLifecycle(t *testing.T) {
	for _, state := range []rootPoolState{rootPoolStateActive, rootPoolStatePending} {
		t.Run(string(state), func(t *testing.T) {
			base := memory.New()
			client := newTestClient(base)
			mustCreatePool(t, client, "root", "10.0.0.0/16")
			mustCreatePool(t, client, "other", "10.1.0.0/16")
			setRootRegistryStateForTest(t, base, "root", state)

			recorder := &recordingStore{Storage: base}
			assertNoError(t, newTestClient(recorder).DeletePool(t.Context(), "root"))

			want := []string{
				rootPoolRegistryKey,
				reservationsKey("root"),
				poolKey("root"),
				rootPoolRegistryKey,
			}
			if writes := recorder.writeKeys(); !slices.Equal(writes, want) {
				t.Fatalf("DeletePool() writes = %v, want %v", writes, want)
			}

			assertRootPoolAbsent(t, base, "root")
			assertRegistryPoolIDs(t, base, "other")
		})
	}
}

func TestDeleteRootPoolAC15RejectsNonemptyBeforeLifecycleTransition(t *testing.T) {
	base := memory.New()
	client := newTestClient(base)
	mustCreatePool(t, client, "root", "10.0.0.0/16")
	_, err := client.Allocate(t.Context(), "root", AllocationSpec{PrefixLength: 24})
	assertNoError(t, err)

	recorder := &recordingStore{Storage: base}
	assertConflictReason(t, newTestClient(recorder).DeletePool(t.Context(), "root"), "pool_not_empty")

	if writes := recorder.writeKeys(); len(writes) != 0 {
		t.Fatalf("DeletePool() wrote %v for nonempty root", writes)
	}

	assertUsableRootRegistryEntry(t, base, "root", 4, []netip.Prefix{netip.MustParsePrefix("10.0.0.0/16")})
}

func TestDeleteRootPoolAC15RepeatedDeletePreservesReplacementIncarnation(t *testing.T) {
	base := memory.New()
	client := newTestClient(base)
	mustCreatePool(t, client, "root", "10.0.0.0/16")
	mustCreatePool(t, client, "other", "10.1.0.0/16")
	setRootRegistryStateForTest(t, base, "root", rootPoolStateDeleting)
	seedReplacementRootDocumentsForTest(t, base, "root", "22222222222222222222222222222222")

	assertNoError(t, client.DeletePool(t.Context(), "root"))

	assertUsableRootDocumentsForTest(t, base, "root", "22222222222222222222222222222222")
	assertRegistryPoolIDs(t, base, "other")
	assertUsableRootRegistryEntry(t, base, "other", 4, []netip.Prefix{netip.MustParsePrefix("10.1.0.0/16")})
}

func TestDeleteRootPoolAC15RepeatedDeleteDoesNotAdoptNewDeletingIncarnation(t *testing.T) {
	base := memory.New()
	client := newTestClient(base)
	mustCreatePool(t, client, "root", "10.0.0.0/16")
	mustCreatePool(t, client, "other", "10.1.0.0/16")
	setRootRegistryStateForTest(t, base, "root", rootPoolStateDeleting)
	rawDelete(t, base, reservationsKey("root"))
	rawDelete(t, base, poolKey("root"))

	store := &replaceRootRegistryOnFifthGetStore{
		Storage:     base,
		incarnation: "22222222222222222222222222222222",
	}
	if err := newTestClient(store).DeletePool(t.Context(), "root"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("DeletePool() error = %v, want ErrNotFound", err)
	}

	registry := readRootRegistryForTest(t, base)
	for _, entry := range registry.Roots {
		if entry.PoolID == "root" {
			if entry.Incarnation != store.incarnation || entry.State != rootPoolStateDeleting {
				t.Fatalf("replacement registry entry = %#v", entry)
			}

			return
		}
	}

	t.Fatal("replacement registry entry was removed")
}

func TestDeleteRootPoolAC15MismatchedActiveIncarnationPreservesDocuments(t *testing.T) {
	const replacement = "22222222222222222222222222222222"

	for _, test := range []struct {
		name string
		seed func(t *testing.T, base storage.Storage)
	}{
		{
			name: "both documents mismatched",
			seed: func(t *testing.T, base storage.Storage) {
				seedReplacementRootDocumentsForTest(t, base, "root", replacement)
			},
		},
		{
			name: "matching pool with mismatched reservations",
			seed: func(t *testing.T, base storage.Storage) {
				rawDelete(t, base, reservationsKey("root"))
				rawCreateReservations(t, base, "root", replacement, nil)
			},
		},
		{
			name: "mismatched pool with matching reservations",
			seed: func(t *testing.T, base storage.Storage) {
				rawDelete(t, base, poolKey("root"))

				poolData, err := encodePoolDocument(poolDocument{
					Pool: Pool{
						ID:     "root",
						Family: 4,
						CIDRs:  []netip.Prefix{netip.MustParsePrefix("10.0.0.0/16")},
						Policy: PoolPolicy{Strategy: StrategyLowest},
					},
					Incarnation: replacement,
				})
				assertNoError(t, err)
				_, err = base.CreateIfAbsent(t.Context(), poolKey("root"), poolData)
				assertNoError(t, err)
			},
		},
	} {
		for _, state := range []rootPoolState{rootPoolStateActive, rootPoolStatePending} {
			t.Run(test.name+"/"+string(state), func(t *testing.T) {
				base := memory.New()
				client := newTestClient(base)
				mustCreatePool(t, client, "root", "10.0.0.0/16")
				mustCreatePool(t, client, "other", "10.1.0.0/16")
				setRootRegistryStateForTest(t, base, "root", state)
				test.seed(t, base)

				before := readPoolDocumentBytesForTest(t, base, "root")
				recorder := &recordingStore{Storage: base}

				err := newTestClient(recorder).DeletePool(t.Context(), "root")
				if err == nil {
					t.Fatal("DeletePool() error = nil, want inconsistent lifecycle error")
				}

				if writes := recorder.writeKeys(); len(writes) != 0 {
					t.Fatalf("DeletePool() wrote %v for mismatched incarnation", writes)
				}

				after := readPoolDocumentBytesForTest(t, base, "root")
				if !slices.Equal(before.pool, after.pool) ||
					!slices.Equal(before.reservations, after.reservations) {
					t.Fatal("DeletePool() changed documents for mismatched incarnation")
				}

				assertRegistryPoolIDs(t, base, "other", "root")
			})
		}
	}
}

func TestDeleteRootPoolAC15RereadsAmbiguousOutcomes(t *testing.T) {
	tests := []struct {
		name string
		key  string
		land bool
	}{
		{name: "state delete before landing", key: reservationsKey("root")},
		{name: "state delete after landing", key: reservationsKey("root"), land: true},
		{name: "pool delete before landing", key: poolKey("root")},
		{name: "pool delete after landing", key: poolKey("root"), land: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			base := memory.New()
			client := newTestClient(base)
			_, err := client.CreatePool(t.Context(), PoolSpec{
				ID:    "root",
				CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/16")},
			})
			assertNoError(t, err)
			other, err := client.CreatePool(t.Context(), PoolSpec{
				ID:    "other",
				CIDRs: []netip.Prefix{netip.MustParsePrefix("10.1.0.0/16")},
			})
			assertNoError(t, err)
			otherIncarnation := rootIncarnationForTest(t, base, other.ID)

			store := &ambiguousRootDeleteStore{Storage: base, key: test.key, land: test.land}
			assertNoError(t, newTestClient(store).DeletePool(t.Context(), "root"))

			assertRootPoolAbsent(t, base, "root")
			assertRegistryPoolIDs(t, base, "other")
			assertUsableRootDocumentsForTest(t, base, "other", otherIncarnation)
		})
	}
}

func TestDeleteRootPoolAC15RereadsAmbiguousRegistryTransition(t *testing.T) {
	for _, land := range []bool{false, true} {
		t.Run(fmt.Sprintf("land=%v", land), func(t *testing.T) {
			base := memory.New()
			client := newTestClient(base)
			mustCreatePool(t, client, "root", "10.0.0.0/16")
			other := mustCreatePool(t, client, "other", "10.1.0.0/16")
			otherIncarnation := rootIncarnationForTest(t, base, other.ID)

			store := &unknownPutRootRegistryStore{Storage: base, landUnknownPut: land}
			assertNoError(t, newTestClient(store).DeletePool(t.Context(), "root"))

			assertRootPoolAbsent(t, base, "root")
			assertRegistryPoolIDs(t, base, "other")
			assertUsableRootDocumentsForTest(t, base, "other", otherIncarnation)
		})
	}
}

func rootIncarnationForTest(t *testing.T, store storage.Storage, poolID string) string {
	t.Helper()

	documents, err := newTestClient(store).readPoolDocuments(t.Context(), poolID)
	assertNoError(t, err)

	return documents.pool.Incarnation
}

type ambiguousRootDeleteStore struct {
	storage.Storage
	key   string
	land  bool
	fired atomic.Bool
}

func (store *ambiguousRootDeleteStore) DeleteIfMatch(
	ctx context.Context,
	key string,
	version storage.Version,
) error {
	if key != store.key || !store.fired.CompareAndSwap(false, true) {
		return store.Storage.DeleteIfMatch(ctx, key, version)
	}

	if store.land {
		if err := store.Storage.DeleteIfMatch(ctx, key, version); err != nil {
			return err
		}
	}

	return storage.ErrUnknownOutcome
}

type replaceRootRegistryOnFifthGetStore struct {
	storage.Storage
	incarnation string
	gets        atomic.Int32
}

func (store *replaceRootRegistryOnFifthGetStore) Get(
	ctx context.Context,
	key string,
) ([]byte, storage.Version, error) {
	data, version, err := store.Storage.Get(ctx, key)
	if err != nil || key != rootPoolRegistryKey || store.gets.Add(1) != 5 {
		return data, version, err
	}

	registry, err := decodeRootPoolRegistry(data)
	if err != nil {
		return nil, "", err
	}

	for index := range registry.Roots {
		if registry.Roots[index].PoolID == "root" {
			registry.Roots[index].Incarnation = store.incarnation
		}
	}

	data, err = encodeRootPoolRegistry(registry)
	if err != nil {
		return nil, "", err
	}

	if _, err = store.PutIfMatch(ctx, key, data, version); err != nil {
		return nil, "", err
	}

	return store.Storage.Get(ctx, key)
}

type failSecondRootRegistryPutStore struct {
	storage.Storage
	err  error
	puts atomic.Int32
}

func (store *failSecondRootRegistryPutStore) PutIfMatch(
	ctx context.Context,
	key string,
	data []byte,
	version storage.Version,
) (storage.Version, error) {
	if key == rootPoolRegistryKey && store.puts.Add(1) == 2 {
		return "", store.err
	}

	return store.Storage.PutIfMatch(ctx, key, data, version)
}

func setRootRegistryStateForTest(t *testing.T, store storage.Storage, poolID string, state rootPoolState) {
	t.Helper()

	data, version, err := store.Get(t.Context(), rootPoolRegistryKey)
	assertNoError(t, err)
	registry, err := decodeRootPoolRegistry(data)
	assertNoError(t, err)

	found := false

	for index := range registry.Roots {
		if registry.Roots[index].PoolID == poolID {
			registry.Roots[index].State = state
			found = true
		}
	}

	if !found {
		t.Fatalf("registry is missing root %q", poolID)
	}

	data, err = encodeRootPoolRegistry(registry)
	assertNoError(t, err)
	_, err = store.PutIfMatch(t.Context(), rootPoolRegistryKey, data, version)
	assertNoError(t, err)
}

func seedReplacementRootDocumentsForTest(t *testing.T, store storage.Storage, poolID, incarnation string) {
	t.Helper()

	rawDelete(t, store, reservationsKey(poolID))
	rawDelete(t, store, poolKey(poolID))
	seedLegacyRootPoolForTest(t, store, Pool{
		ID:     poolID,
		Family: 4,
		CIDRs:  []netip.Prefix{netip.MustParsePrefix("10.0.0.0/16")},
	}, incarnation)
}

func assertUsableRootDocumentsForTest(t *testing.T, store storage.Storage, poolID, incarnation string) {
	t.Helper()

	documents, err := newTestClient(store).readPoolDocuments(t.Context(), poolID)
	assertNoError(t, err)

	if !documents.usable() || documents.pool.Incarnation != incarnation {
		t.Fatalf("root %q documents = %#v, want usable incarnation %s", poolID, documents, incarnation)
	}
}

type poolDocumentBytes struct {
	pool         []byte
	reservations []byte
}

func readPoolDocumentBytesForTest(t *testing.T, store storage.Storage, poolID string) poolDocumentBytes {
	t.Helper()

	pool, _, err := store.Get(t.Context(), poolKey(poolID))
	assertNoError(t, err)
	reservations, _, err := store.Get(t.Context(), reservationsKey(poolID))
	assertNoError(t, err)

	return poolDocumentBytes{pool: pool, reservations: reservations}
}
