// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/appvia/ipam/storage"
	"github.com/appvia/ipam/storage/memory"
)

func TestMigrateAllocationsPreviousReleaseStore(t *testing.T) {
	for _, schema := range []int{1, 2} {
		t.Run("AC-40/schema-"+string(rune('0'+schema)), func(t *testing.T) {
			store := memory.New()
			clock := func() time.Time { return time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC) }
			previous := New(store, WithClock(clock), WithSleeper(noSleep))
			policy := PoolPolicy{Strategy: StrategyLowest}
			poolCIDR := "10.0.0.0/24"
			prefixLength := 26

			if schema == 2 {
				poolCIDR = "10.0.0.0/25"
				prefixLength = 25
				policy = PoolPolicy{
					Strategy: StrategyBestFit,
					Cooldown: Cooldown{Mode: CooldownStrict, Duration: time.Hour},
				}
			}

			_, err := previous.CreatePool(t.Context(), PoolSpec{
				ID: "prod", CIDRs: []netip.Prefix{netip.MustParsePrefix(poolCIDR)}, Policy: policy,
			})
			assertNoError(t, err)

			allocation, err := previous.Allocate(t.Context(), "prod", AllocationSpec{
				ID: testAllocationID, PrefixLength: prefixLength, Description: "synthetic",
			})
			assertNoError(t, err)

			if schema == 2 {
				assertNoError(t, previous.Release(t.Context(), "prod", testAllocationID))
			}

			poolBefore, err := previous.GetPool(t.Context(), "prod")
			assertNoError(t, err)
			legacyBefore := storedBytes(t, store, reservationsKey("prod"))

			bridge := New(store, WithClock(clock), WithSleeper(noSleep))
			report, err := bridge.MigrateAllocations(t.Context())
			assertNoError(t, err)

			if len(report.Migrated) != 1 || report.Migrated[0] != "prod" {
				t.Fatalf("migration report = %#v", report)
			}

			if _, _, err := store.Get(t.Context(), reservationsKey("prod")); !errors.Is(err, storage.ErrNotFound) {
				t.Fatalf("legacy document after migration = %v", err)
			}

			migratedData := storedBytes(t, store, allocationsKey("prod"))
			migrated, err := decodeAllocationsDocument(migratedData, "prod")
			assertNoError(t, err)
			legacy, err := decodeReservationsDocument(legacyBefore, "prod")
			assertNoError(t, err)

			if !allocationDocumentsEqual(legacy, migrated) {
				t.Fatalf("migrated state = %#v, want %#v", migrated, legacy)
			}

			if !bytes.Contains(migratedData, []byte(`"schema_version": 3`)) ||
				!bytes.Contains(migratedData, []byte(`"kind": "allocations"`)) {
				t.Fatalf("migration did not write allocations v3: %s", migratedData)
			}

			poolAfter, err := bridge.GetPool(t.Context(), "prod")
			assertNoError(t, err)

			if !poolsEqual(poolBefore, poolAfter) {
				t.Fatalf("pool after migration = %#v, want %#v", poolAfter, poolBefore)
			}

			if schema == 1 {
				got, err := bridge.GetAllocation(t.Context(), "prod", testAllocationID)
				assertNoError(t, err)

				if !allocationsEqual(got, allocation) {
					t.Fatalf("allocation after migration = %#v, want %#v", got, allocation)
				}

				assertNoError(t, bridge.UpdateAllocationMetadata(
					t.Context(), "prod", testAllocationID, "updated", map[string]string{"stage": "test"},
				))
				assertNoError(t, bridge.Release(t.Context(), "prod", testAllocationID))

				updatedPolicy := PoolPolicy{Strategy: StrategyBestFit}
				assertNoError(t, bridge.UpdatePoolPolicy(t.Context(), "prod", updatedPolicy))

				child, err := bridge.CreatePool(t.Context(), PoolSpec{
					ID: "child", ParentPool: "prod", Request: Request{Kind: RequestNext, PrefixLength: 26},
				})
				assertNoError(t, err)

				if child.ID != "child" {
					t.Fatalf("created child = %#v", child)
				}

				if _, _, err := store.Get(t.Context(), allocationsKey("child")); err != nil {
					t.Fatalf("migrated child allocation state = %v", err)
				}

				if _, _, err := store.Get(t.Context(), reservationsKey("child")); !errors.Is(err, storage.ErrNotFound) {
					t.Fatalf("child recreated legacy state = %v", err)
				}

				assertNoError(t, bridge.DeletePool(t.Context(), "child"))
			} else if _, err := bridge.Allocate(t.Context(), "prod", AllocationSpec{
				ID: testAllocationID, PrefixLength: prefixLength,
			}); !errors.Is(err, ErrPoolExhausted) {
				t.Fatalf("cooldown after migration = %v, want pool exhausted", err)
			}

			if _, _, err := store.Get(t.Context(), reservationsKey("prod")); !errors.Is(err, storage.ErrNotFound) {
				t.Fatalf("post-migration write recreated legacy key: %v", err)
			}

			report, err = bridge.MigrateAllocations(t.Context())
			assertNoError(t, err)

			if len(report.Unchanged) != 1 || report.Unchanged[0] != "prod" || len(report.Migrated) != 0 {
				t.Fatalf("idempotent report = %#v", report)
			}
		})
	}

	t.Run("AC-40/stale conditional delete", func(t *testing.T) {
		base := memory.New()
		previous := newTestClient(base)
		mustCreatePool(t, previous, "prod", "10.0.0.0/24")
		_, err := previous.Allocate(t.Context(), "prod", AllocationSpec{
			ID: testAllocationID, PrefixLength: 26,
		})
		assertNoError(t, err)

		store := &staleDeleteStore{Storage: base}

		report, err := New(store, WithSleeper(noSleep)).MigrateAllocations(t.Context())
		if !errors.Is(err, ErrConflict) {
			t.Fatalf("stale migration = %v, want conflict", err)
		}

		if len(report.Conflicted) != 1 || report.Conflicted[0] != "prod" {
			t.Fatalf("stale migration report = %#v", report)
		}

		if _, _, err := base.Get(t.Context(), allocationsKey("prod")); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("stale migration retained owned target: %v", err)
		}

		bridge := newTestClient(base)
		allocations, err := bridge.ListAllocations(t.Context(), "prod")
		assertNoError(t, err)

		if len(allocations) != 2 || allocations[1].ID != testAllocationID2 {
			t.Fatalf("legacy state after stale migration = %#v", allocations)
		}
	})

	t.Run("AC-40/previous-release child recovery", func(t *testing.T) {
		store := memory.New()
		previous := newTestClient(store)
		mustCreatePool(t, previous, "parent", "10.0.0.0/24")
		_, err := previous.CreatePool(t.Context(), PoolSpec{
			ID: "child", ParentPool: "parent", Request: Request{Kind: RequestNext, PrefixLength: 26},
		})
		assertNoError(t, err)

		bridge := newTestClient(store)
		report, err := bridge.MigrateAllocations(t.Context())
		assertNoError(t, err)

		if len(report.Migrated) != 2 {
			t.Fatalf("child migration report = %#v", report)
		}

		assertNoError(t, bridge.DeletePool(t.Context(), "child"))
		allocations, err := bridge.ListAllocations(t.Context(), "parent")
		assertNoError(t, err)

		if len(allocations) != 0 {
			t.Fatalf("parent carve-outs after migrated child delete = %#v", allocations)
		}

		if _, _, err := store.Get(t.Context(), reservationsKey("parent")); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("parent legacy state recreated = %v", err)
		}
	})
}

func TestMigrateAllocationsCrossVersionSafety(t *testing.T) {
	store := memory.New()
	previous := newTestClient(store)
	mustCreatePool(t, previous, "prod", "10.0.0.0/24")

	preCutover, err := previous.Allocate(t.Context(), "prod", AllocationSpec{
		ID: testAllocationID, PrefixLength: 26,
	})
	assertNoError(t, err)

	bridge := newTestClient(store)
	visible, err := bridge.GetAllocation(t.Context(), "prod", testAllocationID)
	assertNoError(t, err)

	if !allocationsEqual(preCutover, visible) {
		t.Fatalf("bridge read = %#v, want %#v", visible, preCutover)
	}

	cutover := &cutoverOnLegacyWrite{Storage: store}
	stalePrevious := New(cutover, WithSleeper(noSleep), WithMaxAttempts(1))

	_, err = stalePrevious.Allocate(t.Context(), "prod", AllocationSpec{
		ID: testAllocationID2, PrefixLength: 26,
	})
	if err == nil {
		t.Fatal("stale previous-client write unexpectedly succeeded after cutover")
	}

	assertNoError(t, cutover.migrateErr)

	report := cutover.report

	if len(report.Migrated) != 1 {
		t.Fatalf("migration report = %#v", report)
	}

	if _, err := bridge.GetAllocation(t.Context(), "prod", testAllocationID2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stale previous-client allocation = %v, want not found", err)
	}

	newAllocation, err := bridge.Allocate(t.Context(), "prod", AllocationSpec{
		ID: testAllocationID2, PrefixLength: 26,
	})
	assertNoError(t, err)

	if newAllocation.CIDR != netip.MustParsePrefix("10.0.0.64/26") {
		t.Fatalf("post-cutover allocation = %s", newAllocation.CIDR)
	}

	legacy, err := decodeReservationsDocument(migrationLegacyFixture(t, store, "prod"), "prod")
	assertNoError(t, err)
	target, err := encodeAllocationsDocument(legacy)
	assertNoError(t, err)
	_, err = store.CreateIfAbsent(t.Context(), reservationsKey("prod"), migrationLegacyBytes(t, store, legacy))
	assertNoError(t, err)

	// Both keys are present and semantically equal: a resumable command state,
	// but ordinary bridge reads and mutations must fail without writing.
	recorder := &migrationWriteRecorder{Storage: store}
	mixed := New(recorder, WithSleeper(noSleep))
	_, err = mixed.GetPool(t.Context(), "prod")
	assertConflictReason(t, err, "migration_incomplete")

	_, err = mixed.Allocate(t.Context(), "prod", AllocationSpec{
		ID: "01900000-0000-7000-8000-000000000003", PrefixLength: 26,
	})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("mixed-state allocate = %v, want conflict", err)
	}

	if recorder.writes != 0 {
		t.Fatalf("mixed-state bridge made %d writes", recorder.writes)
	}

	if _, err := store.CreateIfAbsent(t.Context(), allocationsKey("prod"), target); !errors.Is(err, storage.ErrPreconditionFailed) {
		t.Fatalf("target already exists: %v", err)
	}

	report, err = bridge.MigrateAllocations(t.Context())
	assertNoError(t, err)

	if len(report.Migrated) != 1 {
		t.Fatalf("resumed migration report = %#v", report)
	}

	if _, _, err := store.Get(t.Context(), reservationsKey("prod")); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("resumed migration legacy key = %v", err)
	}

	different := migrationLegacyFixture(t, store, "prod")
	differentState, err := decodeReservationsDocument(different, "prod")
	assertNoError(t, err)
	delete(differentState.Allocations, testAllocationID2)
	different, err = encodeReservationsDocument(differentState)
	assertNoError(t, err)
	_, err = store.CreateIfAbsent(t.Context(), reservationsKey("prod"), different)
	assertNoError(t, err)

	differingWrites := &migrationWriteRecorder{Storage: store}

	report, err = New(differingWrites, WithSleeper(noSleep)).MigrateAllocations(t.Context())
	if !errors.Is(err, ErrConflict) || len(report.Conflicted) != 1 || differingWrites.writes != 0 {
		t.Fatalf("differing migration = %#v, %v, writes %d", report, err, differingWrites.writes)
	}
}

func TestMigrateAllocationsUnknownOutcomesAC40(t *testing.T) {
	for _, operation := range []string{"create", "delete"} {
		t.Run(operation, func(t *testing.T) {
			base := memory.New()
			previous := newTestClient(base)
			mustCreatePool(t, previous, "prod", "10.0.0.0/24")

			store := &unknownMigrationOutcomeStore{Storage: base, operation: operation}
			report, err := New(store, WithSleeper(noSleep)).MigrateAllocations(t.Context())
			assertNoError(t, err)

			if len(report.Migrated) != 1 || report.Migrated[0] != "prod" {
				t.Fatalf("unknown-%s report = %#v", operation, report)
			}

			if _, _, err := base.Get(t.Context(), reservationsKey("prod")); !errors.Is(err, storage.ErrNotFound) {
				t.Fatalf("unknown-%s retained legacy state: %v", operation, err)
			}

			storedBytes(t, base, allocationsKey("prod"))
		})
	}
}

func TestMigrateAllocationsResumesAfterInterruptionAC40(t *testing.T) {
	base := memory.New()
	mustCreatePool(t, newTestClient(base), "prod", "10.0.0.0/24")
	interrupted := &interruptedMigrationStore{Storage: base}

	report, err := New(interrupted, WithSleeper(noSleep)).MigrateAllocations(t.Context())
	if err == nil || len(report.Unresolved) != 1 {
		t.Fatalf("interrupted migration = %#v, %v", report, err)
	}

	storedBytes(t, base, reservationsKey("prod"))
	storedBytes(t, base, allocationsKey("prod"))

	report, err = newTestClient(base).MigrateAllocations(t.Context())
	assertNoError(t, err)

	if len(report.Migrated) != 1 || report.Migrated[0] != "prod" {
		t.Fatalf("resumed migration report = %#v", report)
	}
}

type interruptedMigrationStore struct {
	storage.Storage
	fired bool
}

func (s *interruptedMigrationStore) CreateIfAbsent(
	ctx context.Context, key string, data []byte,
) (storage.Version, error) {
	version, err := s.Storage.CreateIfAbsent(ctx, key, data)
	if err == nil && key == allocationsKey("prod") && !s.fired {
		s.fired = true

		return "", errors.New("migration interrupted after target creation")
	}

	return version, err
}

type unknownMigrationOutcomeStore struct {
	storage.Storage
	operation string
	fired     bool
}

func (s *unknownMigrationOutcomeStore) CreateIfAbsent(
	ctx context.Context, key string, data []byte,
) (storage.Version, error) {
	version, err := s.Storage.CreateIfAbsent(ctx, key, data)
	if err == nil && key == allocationsKey("prod") && s.operation == "create" && !s.fired {
		s.fired = true

		return "", fmt.Errorf("create landed: %w", storage.ErrUnknownOutcome)
	}

	return version, err
}

func (s *unknownMigrationOutcomeStore) DeleteIfMatch(
	ctx context.Context, key string, version storage.Version,
) error {
	err := s.Storage.DeleteIfMatch(ctx, key, version)
	if err == nil && key == reservationsKey("prod") && s.operation == "delete" && !s.fired {
		s.fired = true

		return fmt.Errorf("delete landed: %w", storage.ErrUnknownOutcome)
	}

	return err
}

type migrationWriteRecorder struct {
	storage.Storage
	writes int
}

type cutoverOnLegacyWrite struct {
	storage.Storage
	once       sync.Once
	report     MigrationReport
	migrateErr error
}

func (s *cutoverOnLegacyWrite) PutIfMatch(
	ctx context.Context, key string, data []byte, version storage.Version,
) (storage.Version, error) {
	if key == reservationsKey("prod") {
		s.once.Do(func() {
			s.report, s.migrateErr = New(s.Storage, WithSleeper(noSleep)).MigrateAllocations(ctx)
		})
	}

	if s.migrateErr != nil {
		return "", s.migrateErr
	}

	return s.Storage.PutIfMatch(ctx, key, data, version)
}

func (s *migrationWriteRecorder) CreateIfAbsent(ctx context.Context, key string, data []byte) (storage.Version, error) {
	s.writes++
	return s.Storage.CreateIfAbsent(ctx, key, data)
}

func (s *migrationWriteRecorder) PutIfMatch(
	ctx context.Context, key string, data []byte, version storage.Version,
) (storage.Version, error) {
	s.writes++
	return s.Storage.PutIfMatch(ctx, key, data, version)
}

func (s *migrationWriteRecorder) DeleteIfMatch(ctx context.Context, key string, version storage.Version) error {
	s.writes++
	return s.Storage.DeleteIfMatch(ctx, key, version)
}

func migrationLegacyFixture(t *testing.T, store storage.Storage, poolID string) []byte {
	t.Helper()

	newData := storedBytes(t, store, allocationsKey(poolID))
	state, err := decodeAllocationsDocument(newData, poolID)
	assertNoError(t, err)

	return migrationLegacyBytes(t, store, state)
}

func migrationLegacyBytes(t *testing.T, _ storage.Storage, state reservationsDocument) []byte {
	t.Helper()

	data, err := encodeReservationsDocument(state)
	assertNoError(t, err)

	return data
}

type staleDeleteStore struct {
	storage.Storage
	once sync.Once
	err  error
}

func (s *staleDeleteStore) DeleteIfMatch(ctx context.Context, key string, version storage.Version) error {
	if key == reservationsKey("prod") {
		s.once.Do(func() {
			data, current, err := s.Get(ctx, key)
			if err != nil {
				s.err = err

				return
			}

			state, err := decodeReservationsDocument(data, "prod")
			if err == nil {
				state.Allocations[testAllocationID2] = Allocation{
					ID: testAllocationID2, PoolID: "prod", Request: Request{Kind: RequestNext, PrefixLength: 26},
					CIDR: netip.MustParsePrefix("10.0.0.64/26"), CreatedAt: time.Unix(1, 0).UTC(),
				}

				data, err = encodeReservationsDocument(state)
			}

			if err == nil {
				_, err = s.PutIfMatch(ctx, key, data, current)
			}

			s.err = err
		})
	}

	if s.err != nil {
		return s.err
	}

	return s.Storage.DeleteIfMatch(ctx, key, version)
}
