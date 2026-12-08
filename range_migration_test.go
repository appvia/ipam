// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/appvia/ipam/internal/document"
	"github.com/appvia/ipam/storage"
	"github.com/appvia/ipam/storage/memory"
)

func TestMigrateRangesPreservesRootAndChildAC27AC28AC34(t *testing.T) {
	t.Parallel()

	store := memory.New()
	client := newTestClient(store)
	root, child, rootAllocations, childAllocations := createRangeMigrationFixture(t, client)

	report, err := client.MigrateRanges(t.Context())
	assertNoError(t, err)

	if got := report.Migrated; !slices.Equal(got, []string{"child", "root"}) {
		t.Fatalf("migrated = %v, want child and root", got)
	}

	assertMigratedRangeFixture(t, client, store, root, child, rootAllocations, childAllocations)
}

func TestMigrateRangesEquivalentRerunWritesNothingAC29(t *testing.T) {
	t.Parallel()

	store := memory.New()
	client := newTestClient(store)
	root, child, rootAllocations, childAllocations := createRangeMigrationFixture(t, client)

	_, err := client.MigrateRanges(t.Context())
	assertNoError(t, err)
	assertMigratedRangeFixture(t, client, store, root, child, rootAllocations, childAllocations)

	before := rangeMigrationSnapshot(t, store)
	recording := &migrationRecordingStore{Storage: store}
	report, err := New(recording, WithSleeper(noSleep)).MigrateRanges(t.Context())
	assertNoError(t, err)

	if len(report.Migrated) != 0 || !slices.Equal(report.Unchanged, []string{"child", "root"}) {
		t.Fatalf("rerun report = %#v", report)
	}

	if len(recording.writes) != 0 {
		t.Fatalf("equivalent rerun writes = %v", recording.writes)
	}

	if after := rangeMigrationSnapshot(t, store); !reflect.DeepEqual(after, before) {
		t.Fatalf("equivalent rerun changed stored state")
	}
}

func TestMigrateRangesPreMigrationReadsDoNotPersistAC30(t *testing.T) {
	t.Parallel()

	store := memory.New()
	creator := newTestClient(store)
	root, _, _, _ := createRangeMigrationFixture(t, creator)
	before := rangeMigrationSnapshot(t, store)
	recording := &migrationRecordingStore{Storage: store}

	got, err := New(recording, WithSleeper(noSleep)).GetPool(t.Context(), root.ID)
	assertNoError(t, err)

	if !reflect.DeepEqual(got.Ranges, root.Ranges) {
		t.Fatalf("ranges = %#v, want %#v", got.Ranges, root.Ranges)
	}

	if len(recording.writes) != 0 {
		t.Fatalf("pre-migration read writes = %v", recording.writes)
	}

	if after := rangeMigrationSnapshot(t, store); !reflect.DeepEqual(after, before) {
		t.Fatalf("pre-migration read changed stored state")
	}
}

func TestMigrateRangesBlocksNewCreatesUntilComplete(t *testing.T) {
	t.Parallel()

	store := memory.New()
	creator := newTestClient(store)
	mustCreatePool(t, creator, "existing", "10.0.0.0/24")

	interrupted := &interruptRangeMigrationStore{Storage: store, failKey: poolKey("existing")}

	_, err := New(interrupted, WithSleeper(noSleep)).MigrateRanges(t.Context())
	if err == nil {
		t.Fatal("interrupted migration unexpectedly succeeded")
	}

	recording := &migrationRecordingStore{Storage: store}

	_, err = New(recording, WithSleeper(noSleep)).CreatePool(t.Context(), PoolSpec{
		ID: "new", CIDRs: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")},
	})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("create during migration = %v, want conflict", err)
	}

	if len(recording.writes) != 0 {
		t.Fatalf("blocked create writes = %v", recording.writes)
	}
}

func TestMigrateRangesCannotCompleteAcrossActiveCreate(t *testing.T) {
	t.Parallel()

	base := memory.New()
	mustCreatePool(t, newTestClient(base), "existing", "10.0.0.0/24")
	store := &gatedPoolCreateFenceStore{
		Storage: base, created: make(chan struct{}), proceed: make(chan struct{}),
	}
	created := make(chan error, 1)

	go func() {
		_, err := New(store, WithSleeper(noSleep)).CreatePool(t.Context(), PoolSpec{
			ID: "new", CIDRs: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")},
		})
		created <- err
	}()

	<-store.created

	_, err := newTestClient(base).MigrateRanges(t.Context())
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("migration with active create = %v, want conflict", err)
	}

	registry := readRootPoolRegistryForRangeMigrationTest(t, base)
	if registry.RangeMigration != rootPoolRangeMigrationInProgress {
		t.Fatalf("registry migration = %q, want in progress", registry.RangeMigration)
	}

	close(store.proceed)

	if err := <-created; !errors.Is(err, ErrConflict) {
		t.Fatalf("create crossing migration = %v, want conflict", err)
	}

	if keys, err := base.List(t.Context(), poolCreateFencesPrefix); err != nil || len(keys) != 0 {
		t.Fatalf("create fences after create = %v, %v", keys, err)
	}

	_, err = newTestClient(base).MigrateRanges(t.Context())
	assertNoError(t, err)

	if registry = readRootPoolRegistryForRangeMigrationTest(t, base); registry.RangeMigration != rootPoolRangeMigrationComplete {
		t.Fatalf("registry migration = %q, want complete", registry.RangeMigration)
	}
}

func TestMigrateRangesRecoversAbandonedCreateFence(t *testing.T) {
	t.Parallel()

	base := memory.New()
	mustCreatePool(t, newTestClient(base), "existing", "10.0.0.0/24")

	incarnation := "0123456789abcdef0123456789abcdef"
	_, err := base.CreateIfAbsent(
		t.Context(), poolCreateFenceKey("abandoned", incarnation), []byte(incarnation),
	)
	assertNoError(t, err)

	_, err = newTestClient(base).MigrateRanges(t.Context())
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("migration with abandoned fence = %v, want conflict", err)
	}

	assertNoError(t, newTestClient(base).RecoverPoolCreate(t.Context(), "abandoned"))

	if _, _, err := base.Get(t.Context(), poolCreateFenceKey("abandoned", incarnation)); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("abandoned fence after recovery = %v", err)
	}

	_, err = newTestClient(base).MigrateRanges(t.Context())
	assertNoError(t, err)
}

func TestMigrateRangesCompletedRegistryCreatesV3V4State(t *testing.T) {
	t.Parallel()

	store := memory.New()
	client := newTestClient(store)
	mustCreatePool(t, client, "existing", "10.0.0.0/24")
	_, err := client.MigrateRanges(t.Context())
	assertNoError(t, err)

	root, err := client.CreatePool(t.Context(), PoolSpec{
		ID: "new-root", CIDRs: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")},
	})
	assertNoError(t, err)
	child, err := client.CreatePool(t.Context(), PoolSpec{
		ID: "new-child", ParentPool: root.ID,
		Request: Request{Kind: RequestNext, PrefixLength: 26},
	})
	assertNoError(t, err)

	for _, pool := range []Pool{root, child} {
		poolData := storedBytes(t, store, poolKey(pool.ID))
		poolDocument, err := decodePoolDocument(poolData, pool.ID)
		assertNoError(t, err)

		if poolDocument.SchemaVersion != document.SchemaVersionV3 {
			t.Fatalf("%s pool schema = %d", pool.ID, poolDocument.SchemaVersion)
		}

		stateData := storedBytes(t, store, allocationsKey(pool.ID))
		state, err := decodeAllocationsDocument(stateData, pool.ID)
		assertNoError(t, err)

		if state.SchemaVersion != document.SchemaVersionV4 {
			t.Fatalf("%s allocation schema = %d", pool.ID, state.SchemaVersion)
		}
	}
}

func TestMigrateRangesResumesFaultsAC27AC28(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		operation string
		key       string
	}{
		{name: "registry transition", operation: "put", key: rootPoolRegistryKey},
		{name: "pool marker", operation: "put", key: poolKey("child")},
		{name: "target creation", operation: "create", key: allocationsKey("child")},
		{name: "legacy deletion", operation: "delete", key: reservationsKey("child")},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			base := memory.New()
			client := newTestClient(base)
			root, child, rootAllocations, childAllocations := createRangeMigrationFixture(t, client)
			fault := &rangeMigrationFaultStore{
				Storage: base, operation: test.operation, key: test.key,
			}

			if _, err := New(fault, WithSleeper(noSleep)).MigrateRanges(t.Context()); err == nil {
				t.Fatal("faulted migration unexpectedly succeeded")
			}

			report, err := client.MigrateRanges(t.Context())
			assertNoError(t, err)

			if len(report.Conflicted) != 0 || len(report.Unresolved) != 0 {
				t.Fatalf("resumed report = %#v", report)
			}

			assertMigratedRangeFixture(
				t, client, base, root, child, rootAllocations, childAllocations,
			)
		})
	}
}

func TestMigrateRangesUnknownOutcomesResumeOrConfirm(t *testing.T) {
	t.Parallel()

	for _, operation := range []struct {
		name string
		op   string
		key  string
	}{
		{name: "registry", op: "put", key: rootPoolRegistryKey},
		{name: "marker", op: "put", key: poolKey("child")},
		{name: "target", op: "create", key: allocationsKey("child")},
		{name: "delete", op: "delete", key: reservationsKey("child")},
	} {
		t.Run("landed-"+operation.name, func(t *testing.T) {
			base := memory.New()
			client := newTestClient(base)
			root, child, rootAllocations, childAllocations := createRangeMigrationFixture(t, client)
			fault := &rangeMigrationFaultStore{
				Storage: base, operation: operation.op, key: operation.key,
				land: true, unknown: true,
			}

			_, err := New(fault, WithSleeper(noSleep)).MigrateRanges(t.Context())
			assertNoError(t, err)
			assertMigratedRangeFixture(
				t, client, base, root, child, rootAllocations, childAllocations,
			)
		})
	}
}

func TestMigrateRangesUnknownDroppedOutcomesAreRereadAndResumed(t *testing.T) {
	t.Parallel()

	for _, operation := range []struct {
		name string
		op   string
		key  string
	}{
		{name: "marker", op: "put", key: poolKey("child")},
		{name: "target", op: "create", key: allocationsKey("child")},
		{name: "delete", op: "delete", key: reservationsKey("child")},
	} {
		t.Run(operation.name, func(t *testing.T) {
			base := memory.New()
			client := newTestClient(base)
			root, child, rootAllocations, childAllocations := createRangeMigrationFixture(t, client)
			fault := &rangeMigrationFaultStore{
				Storage: base, operation: operation.op, key: operation.key, unknown: true,
			}

			report, err := New(fault, WithSleeper(noSleep)).MigrateRanges(t.Context())
			if err == nil || len(report.Unresolved) == 0 {
				t.Fatalf("dropped unknown report = %#v, %v", report, err)
			}

			_, err = client.MigrateRanges(t.Context())
			assertNoError(t, err)
			assertMigratedRangeFixture(
				t, client, base, root, child, rootAllocations, childAllocations,
			)
		})
	}
}

func TestMigrateRangesConflictingTargetIsNotDeleted(t *testing.T) {
	t.Parallel()

	base := memory.New()
	client := newTestClient(base)
	createRangeMigrationFixture(t, client)

	fault := &rangeMigrationFaultStore{
		Storage: base, operation: "create", key: allocationsKey("root"),
	}

	_, err := New(fault, WithSleeper(noSleep)).MigrateRanges(t.Context())
	if err == nil {
		t.Fatal("target interruption unexpectedly succeeded")
	}

	state, err := client.readRangeMigrationState(t.Context(), "root")
	assertNoError(t, err)
	different, err := rangeMigrationTarget(state.pool, *state.legacy)
	assertNoError(t, err)

	different.Ranges[0].Name = "different"
	differentData, err := encodeAllocationsDocument(different)
	assertNoError(t, err)
	_, err = base.CreateIfAbsent(t.Context(), allocationsKey("root"), differentData)
	assertNoError(t, err)

	report, err := client.MigrateRanges(t.Context())
	if !errors.Is(err, ErrConflict) || !slices.Equal(report.Conflicted, []string{"root"}) {
		t.Fatalf("conflicting target report = %#v, %v", report, err)
	}

	storedBytes(t, base, reservationsKey("root"))
	observed, _, err := base.Get(t.Context(), allocationsKey("root"))
	assertNoError(t, err)

	if !bytes.Equal(observed, differentData) {
		t.Fatal("conflicting target was adopted or replaced")
	}
}

func TestMigrateRangesDeterministicTrialsNFR6(t *testing.T) {
	for trial := 0; trial < 100; trial++ {
		base := memory.New()
		client := New(
			base,
			WithRand(bytes.NewReader(bytes.Repeat([]byte{byte(trial + 1)}, 128))),
			WithSleeper(noSleep),
		)
		root, child, rootAllocations, childAllocations := createRangeMigrationFixture(t, client)

		_, err := client.MigrateRanges(t.Context())
		assertNoError(t, err)
		assertMigratedRangeFixture(
			t, client, base, root, child, rootAllocations, childAllocations,
		)

		before := rangeMigrationSnapshot(t, base)
		recording := &migrationRecordingStore{Storage: base}
		report, err := New(recording, WithSleeper(noSleep)).MigrateRanges(t.Context())
		assertNoError(t, err)

		if len(report.Migrated) != 0 || !slices.Equal(report.Unchanged, []string{"child", "root"}) {
			t.Fatalf("trial %d rerun report = %#v", trial, report)
		}

		if len(recording.writes) != 0 {
			t.Fatalf("trial %d equivalent rerun writes = %v", trial, recording.writes)
		}

		if after := rangeMigrationSnapshot(t, base); !reflect.DeepEqual(after, before) {
			t.Fatalf("trial %d changed stored state", trial)
		}
	}
}

func createRangeMigrationFixture(t *testing.T, client *Client) (Pool, Pool, []Allocation, []Allocation) {
	t.Helper()

	root, err := client.CreatePool(t.Context(), PoolSpec{
		ID: "root",
		CIDRs: []netip.Prefix{
			netip.MustParsePrefix("10.0.0.0/16"),
			netip.MustParsePrefix("192.0.2.0/24"),
		},
		Description: "synthetic root",
		Labels:      map[string]string{"environment": "test"},
		Policy: PoolPolicy{
			Strategy: StrategyBestFit,
			Cooldown: Cooldown{Mode: CooldownStrict, Duration: time.Hour},
		},
	})
	assertNoError(t, err)

	rootAllocation, err := client.Allocate(t.Context(), root.ID, AllocationSpec{
		ID: testAllocationID, CIDR: netip.MustParsePrefix("192.0.2.0/25"),
		Description: "synthetic allocation", Labels: map[string]string{"owner": "test"},
	})
	assertNoError(t, err)

	child, err := client.CreatePool(t.Context(), PoolSpec{
		ID: "child", ParentPool: root.ID,
		Request:     Request{Kind: RequestNext, PrefixLength: 24},
		Description: "synthetic child", Labels: map[string]string{"kind": "child"},
		Policy: PoolPolicy{Strategy: StrategyLowest},
	})
	assertNoError(t, err)

	childAllocation, err := client.Allocate(t.Context(), child.ID, AllocationSpec{
		ID: testAllocationID2, PrefixLength: 26,
	})
	assertNoError(t, err)

	rootAllocations, err := client.ListAllocations(t.Context(), root.ID)
	assertNoError(t, err)
	childAllocations, err := client.ListAllocations(t.Context(), child.ID)
	assertNoError(t, err)

	if len(root.Ranges) != 2 || len(child.Ranges) != 1 ||
		rootAllocation.ID != testAllocationID || childAllocation.ID != testAllocationID2 {
		t.Fatal("invalid range migration fixture")
	}

	return root, child, rootAllocations, childAllocations
}

func assertMigratedRangeFixture(
	t *testing.T,
	client *Client,
	store storage.Storage,
	wantRoot, wantChild Pool,
	wantRootAllocations, wantChildAllocations []Allocation,
) {
	t.Helper()

	for poolID, wantPool := range map[string]Pool{"root": wantRoot, "child": wantChild} {
		poolData := storedBytes(t, store, poolKey(poolID))
		pool, err := decodePoolDocument(poolData, poolID)
		assertNoError(t, err)

		if pool.SchemaVersion != document.SchemaVersionV3 {
			t.Fatalf("%s pool schema = %d", poolID, pool.SchemaVersion)
		}

		stateData := storedBytes(t, store, allocationsKey(poolID))
		state, err := decodeAllocationsDocument(stateData, poolID)
		assertNoError(t, err)

		if state.SchemaVersion != document.SchemaVersionV4 {
			t.Fatalf("%s allocation schema = %d", poolID, state.SchemaVersion)
		}

		if _, _, err := store.Get(t.Context(), reservationsKey(poolID)); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("%s legacy state error = %v", poolID, err)
		}

		gotPool, err := client.GetPool(t.Context(), poolID)
		assertNoError(t, err)

		if !reflect.DeepEqual(gotPool, wantPool) {
			t.Fatalf("%s pool = %#v, want %#v", poolID, gotPool, wantPool)
		}
	}

	rootAllocations, err := client.ListAllocations(t.Context(), "root")
	assertNoError(t, err)

	if !reflect.DeepEqual(rootAllocations, wantRootAllocations) {
		t.Fatalf("root allocations = %#v, want %#v", rootAllocations, wantRootAllocations)
	}

	childAllocations, err := client.ListAllocations(t.Context(), "child")
	assertNoError(t, err)

	if !reflect.DeepEqual(childAllocations, wantChildAllocations) {
		t.Fatalf("child allocations = %#v, want %#v", childAllocations, wantChildAllocations)
	}
}

func rangeMigrationSnapshot(t *testing.T, store storage.Storage) map[string][]byte {
	t.Helper()

	snapshot := make(map[string][]byte)

	for _, prefix := range []string{"pools/", "reservations/", "allocations/"} {
		keys, err := store.List(t.Context(), prefix)
		assertNoError(t, err)

		for _, key := range keys {
			data, _, err := store.Get(t.Context(), key)
			assertNoError(t, err)

			snapshot[key] = data
		}
	}

	return snapshot
}

func readRootPoolRegistryForRangeMigrationTest(t *testing.T, store storage.Storage) rootPoolRegistry {
	t.Helper()

	data, _, err := store.Get(t.Context(), rootPoolRegistryKey)
	assertNoError(t, err)
	registry, err := decodeRootPoolRegistry(data)
	assertNoError(t, err)

	return registry
}

type interruptRangeMigrationStore struct {
	storage.Storage
	failKey string
	failed  bool
}

type rangeMigrationFaultStore struct {
	storage.Storage
	operation string
	key       string
	land      bool
	unknown   bool
	fired     bool
}

type gatedPoolCreateFenceStore struct {
	storage.Storage
	created chan struct{}
	proceed chan struct{}
	once    sync.Once
}

func (store *gatedPoolCreateFenceStore) CreateIfAbsent(
	ctx context.Context,
	key string,
	data []byte,
) (storage.Version, error) {
	version, err := store.Storage.CreateIfAbsent(ctx, key, data)
	if err != nil || len(key) < len(poolCreateFencesPrefix) || key[:len(poolCreateFencesPrefix)] != poolCreateFencesPrefix {
		return version, err
	}

	store.once.Do(func() {
		close(store.created)
		<-store.proceed
	})

	return version, nil
}

func (store *rangeMigrationFaultStore) PutIfMatch(
	ctx context.Context,
	key string,
	data []byte,
	version storage.Version,
) (storage.Version, error) {
	if store.operation != "put" || key != store.key || store.fired {
		return store.Storage.PutIfMatch(ctx, key, data, version)
	}

	store.fired = true
	if store.land {
		if _, err := store.Storage.PutIfMatch(ctx, key, data, version); err != nil {
			return "", err
		}
	}

	if store.unknown {
		return "", storage.ErrUnknownOutcome
	}

	return "", errors.New("range migration fault")
}

func (store *rangeMigrationFaultStore) CreateIfAbsent(
	ctx context.Context,
	key string,
	data []byte,
) (storage.Version, error) {
	if store.operation != "create" || key != store.key || store.fired {
		return store.Storage.CreateIfAbsent(ctx, key, data)
	}

	store.fired = true
	if store.land {
		if _, err := store.Storage.CreateIfAbsent(ctx, key, data); err != nil {
			return "", err
		}
	}

	if store.unknown {
		return "", storage.ErrUnknownOutcome
	}

	return "", errors.New("range migration fault")
}

func (store *rangeMigrationFaultStore) DeleteIfMatch(
	ctx context.Context,
	key string,
	version storage.Version,
) error {
	if store.operation != "delete" || key != store.key || store.fired {
		return store.Storage.DeleteIfMatch(ctx, key, version)
	}

	store.fired = true
	if store.land {
		if err := store.Storage.DeleteIfMatch(ctx, key, version); err != nil {
			return err
		}
	}

	if store.unknown {
		return storage.ErrUnknownOutcome
	}

	return errors.New("range migration fault")
}

func (store *interruptRangeMigrationStore) PutIfMatch(
	ctx context.Context,
	key string,
	data []byte,
	version storage.Version,
) (storage.Version, error) {
	if key == store.failKey && !store.failed {
		store.failed = true

		return "", errors.New("interrupt migration")
	}

	return store.Storage.PutIfMatch(ctx, key, data, version)
}
