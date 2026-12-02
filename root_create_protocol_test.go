// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"slices"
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
	if writes := store.writeKeys(); !slices.Equal(writes, want) {
		t.Fatalf("CreatePool() writes = %v, want %v", writes, want)
	}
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
