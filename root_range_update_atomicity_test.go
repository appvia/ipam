// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"bytes"
	"fmt"
	"net/netip"
	"reflect"
	"slices"
	"testing"
)

func TestUpdatePoolRangesKnownStateConflictRollsBackOwnedReservation(t *testing.T) {
	t.Parallel()

	fixture := newRootRangeUpdateFixture(t, 4)
	desired := append(slices.Clone(fixture.root.Ranges), namedRange("addition", "198.51.100.0/24"))
	before := rangeMigrationSnapshot(t, fixture.store)
	fault := &rootRangeUpdatePreconditionStore{Storage: fixture.store, poolID: fixture.root.ID}

	_, err := New(fault, WithMaxAttempts(8), WithSleeper(noSleep)).UpdatePoolRanges(
		t.Context(), fixture.root.ID, desired,
	)
	if !conflictReason(err, "contention") {
		t.Fatalf("state precondition error = %v, want contention", err)
	}

	if fault.statePuts != 1 {
		t.Fatalf("state CAS attempts = %d, want 1", fault.statePuts)
	}

	if !reflect.DeepEqual(rangeMigrationSnapshot(t, fixture.store), before) {
		t.Fatal("known state failure did not restore byte-equivalent state")
	}
}

func TestUpdatePoolRangesUnknownStateOutcomeIsResolvedByExactReread(t *testing.T) {
	t.Parallel()

	for _, land := range []bool{false, true} {
		t.Run(fmt.Sprintf("landed-%t", land), func(t *testing.T) {
			fixture := newRootRangeUpdateFixture(t, 4)
			desired := append(slices.Clone(fixture.root.Ranges), namedRange("addition", "198.51.100.0/24"))
			before := rangeMigrationSnapshot(t, fixture.store)
			fault := newRootRangeUpdateFaultStore(fixture.store, fixture.root.ID)
			fault.failNextPut(allocationsKey(fixture.root.ID), land)

			updated, err := New(fault, WithMaxAttempts(1), WithSleeper(noSleep)).UpdatePoolRanges(
				t.Context(), fixture.root.ID, desired,
			)
			if fault.stateWriteCount() != 1 {
				t.Fatalf("state CAS attempts = %d, want 1", fault.stateWriteCount())
			}

			if land {
				assertNoError(t, err)

				if len(updated.Ranges) != len(desired) {
					t.Fatalf("landed update ranges = %v", updated.Ranges)
				}

				return
			}

			if !conflictReason(err, "contention") {
				t.Fatalf("dropped unknown outcome error = %v, want contention", err)
			}

			if !reflect.DeepEqual(rangeMigrationSnapshot(t, fixture.store), before) {
				t.Fatal("dropped unknown outcome did not restore byte-equivalent state")
			}
		})
	}
}

func TestUpdatePoolRangesUnknownStateOutcomeKeepsReservationWhenRereadFails(t *testing.T) {
	t.Parallel()

	fixture := newRootRangeUpdateFixture(t, 4)
	desired := append(slices.Clone(fixture.root.Ranges), namedRange("addition", "198.51.100.0/24"))
	stateBefore := storedBytes(t, fixture.store, allocationsKey(fixture.root.ID))
	fault := &rootRangeUpdateUnreadableStore{Storage: fixture.store, poolID: fixture.root.ID}

	_, err := New(fault, WithMaxAttempts(1), WithSleeper(noSleep)).UpdatePoolRanges(
		t.Context(), fixture.root.ID, desired,
	)
	if !conflictReason(err, "contention") {
		t.Fatalf("unknown outcome with failed reread error = %v, want contention", err)
	}

	if !bytes.Equal(storedBytes(t, fixture.store, allocationsKey(fixture.root.ID)), stateBefore) {
		t.Fatal("failed reread changed authoritative state")
	}

	entry := findRootRegistryEntry(t, readRootRegistryForTest(t, fixture.store), fixture.root.ID)
	if entry.State != rootPoolStateUpdating {
		t.Fatalf("ambiguous outcome registry state = %q, want updating", entry.State)
	}

	assertNoError(t, newTestClient(fixture.store).recoverRootPoolRangeUpdates(t.Context()))

	entry = findRootRegistryEntry(t, readRootRegistryForTest(t, fixture.store), fixture.root.ID)
	if entry.State != rootPoolStateActive {
		t.Fatalf("recovered registry state = %q, want active", entry.State)
	}
}

func TestUpdatePoolRangesRecoversAbandonedReservationBeforeRetry(t *testing.T) {
	t.Parallel()

	fixture := newRootRangeUpdateFixture(t, 4)
	desired := append(slices.Clone(fixture.root.Ranges), namedRange("addition", "198.51.100.0/24"))
	pool, _, _, err := fixture.client.readPoolState(t.Context(), "test range update recovery", fixture.root.ID)
	assertNoError(t, err)
	_, err = fixture.client.reserveRootPoolRangeUpdate(t.Context(), pool, namedRangeCIDRs(desired))
	assertNoError(t, err)

	updated, err := fixture.client.UpdatePoolRanges(t.Context(), fixture.root.ID, desired)
	assertNoError(t, err)

	if len(updated.Ranges) != len(desired) {
		t.Fatalf("recovered update ranges = %v", updated.Ranges)
	}

	entry := findRootRegistryEntry(t, readRootRegistryForTest(t, fixture.store), fixture.root.ID)
	if entry.State != rootPoolStateActive {
		t.Fatalf("updated registry state = %q, want active", entry.State)
	}
}

func TestUpdatePoolRangesRecoversCommittedReservationOnEquivalentRetry(t *testing.T) {
	t.Parallel()

	fixture := newRootRangeUpdateFixture(t, 4)
	desired := append(slices.Clone(fixture.root.Ranges), namedRange("addition", "198.51.100.0/24"))
	pool, _, _, err := fixture.client.readPoolState(t.Context(), "test committed update recovery", fixture.root.ID)
	assertNoError(t, err)
	update, err := fixture.client.reserveRootPoolRangeUpdate(t.Context(), pool, namedRangeCIDRs(desired))
	assertNoError(t, err)
	assertNoError(t, commitRootRangeUpdateState(t, fixture.store, update))

	updated, err := fixture.client.UpdatePoolRanges(t.Context(), fixture.root.ID, desired)
	assertNoError(t, err)

	if len(updated.Ranges) != len(desired) {
		t.Fatalf("recovered update ranges = %v", updated.Ranges)
	}

	entry := findRootRegistryEntry(t, readRootRegistryForTest(t, fixture.store), fixture.root.ID)
	if entry.State != rootPoolStateActive || !slices.Equal(entry.CIDRs, namedRangeCIDRs(desired)) {
		t.Fatalf("recovered committed registry entry = %#v", entry)
	}
}

func TestUpdatePoolRangesOverlappingRootReservationWritesNothingToPoolState(t *testing.T) {
	t.Parallel()

	fixture := newRootRangeUpdateFixture(t, 4)
	_, err := fixture.client.CreatePool(t.Context(), PoolSpec{
		ID: "other", CIDRs: []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24")},
	})
	assertNoError(t, err)

	desired := append(slices.Clone(fixture.root.Ranges), namedRange("overlap", "198.51.100.0/25"))
	beforePool := storedBytes(t, fixture.store, poolKey(fixture.root.ID))
	beforeState := storedBytes(t, fixture.store, allocationsKey(fixture.root.ID))
	recording := &migrationRecordingStore{Storage: fixture.store}

	_, err = New(recording, WithSleeper(noSleep)).UpdatePoolRanges(t.Context(), fixture.root.ID, desired)
	assertRangeError(t, err, ErrConflict, RangeReasonOverlap)

	if !slices.Equal(recording.writes, nil) {
		t.Fatalf("overlap state writes = %v", recording.writes)
	}

	if !bytes.Equal(storedBytes(t, fixture.store, poolKey(fixture.root.ID)), beforePool) ||
		!bytes.Equal(storedBytes(t, fixture.store, allocationsKey(fixture.root.ID)), beforeState) {
		t.Fatal("overlap changed pool state")
	}
}
