// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"bytes"
	"context"
	"fmt"
	"net/netip"
	"reflect"
	"slices"
	"testing"

	"github.com/appvia/ipam/storage"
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

func TestUpdatePoolRangesAC15AC52FaultTrialsPreserveCompleteState(t *testing.T) {
	for trial := range 100 {
		boundary := []string{"reservation", "state", "activation"}[trial%3]
		outcome := []string{"definite", "unknown-dropped", "unknown-landed"}[(trial/3)%3]

		t.Run(fmt.Sprintf("trial-%03d-%s-%s", trial, boundary, outcome), func(t *testing.T) {
			fixture := newRootRangeUpdateFixture(t, 4)
			desired := append(
				slices.Clone(fixture.root.Ranges), namedRange("addition", "198.51.100.0/24"),
			)
			canonical, err := canonicalNamedRanges(desired, 4)
			assertNoError(t, err)

			desired = canonical
			initial := readRootRangeState(t, fixture.store, fixture.root.ID)
			poolBefore := storedBytes(t, fixture.store, poolKey(fixture.root.ID))
			store := &rangeUpdateBoundaryFaultStore{
				Storage: fixture.store, poolID: fixture.root.ID, boundary: boundary, outcome: outcome,
				stateWrites: map[string]int{},
			}

			updated, err := New(store, WithMaxAttempts(1), WithSleeper(noSleep)).UpdatePoolRanges(
				t.Context(), fixture.root.ID, desired,
			)
			assertFaultTrialOutcome(t, boundary, outcome, desired, updated, err)

			if !store.fired {
				t.Fatal("fault boundary was not exercised")
			}

			assertNoError(t, New(fixture.store, WithMaxAttempts(1), WithSleeper(noSleep)).
				recoverRootPoolRangeUpdates(t.Context()))

			want := initial
			if faultTrialCommits(boundary, outcome) {
				want.Ranges = desired
			}

			assertRangeStateComplete(t, fixture.store, fixture.root.ID, want)

			entry := findRootRegistryEntry(t, readRootRegistryForTest(t, fixture.store), fixture.root.ID)
			if entry.State != rootPoolStateActive ||
				!slices.Equal(entry.CIDRs, namedRangeCIDRs(want.Ranges)) || entry.UpdateID != "" {
				t.Fatalf("registry after fault = %#v", entry)
			}

			if !bytes.Equal(storedBytes(t, fixture.store, poolKey(fixture.root.ID)), poolBefore) {
				t.Fatal("range update changed the pool document")
			}

			for revision, writes := range store.stateWrites {
				if writes != 1 {
					t.Fatalf("state revision %q CAS attempts = %d, want exactly 1", revision, writes)
				}
			}
		})
	}
}

type rangeUpdateBoundaryFaultStore struct {
	storage.Storage
	poolID       string
	boundary     string
	outcome      string
	registryPuts int
	fired        bool
	stateWrites  map[string]int
}

func (store *rangeUpdateBoundaryFaultStore) PutIfMatch(
	ctx context.Context, key string, data []byte, version storage.Version,
) (storage.Version, error) {
	shouldFail := false

	if key == allocationsKey(store.poolID) {
		state, err := decodeAllocationsDocument(data, store.poolID)
		if err != nil {
			return "", err
		}

		store.stateWrites[state.RangeRevision]++
		shouldFail = store.boundary == "state"
	}

	if key == rootPoolRegistryKey {
		store.registryPuts++
		shouldFail = store.boundary == "reservation" && store.registryPuts == 1 ||
			store.boundary == "activation" && store.registryPuts == 2
	}

	if !store.fired && shouldFail {
		store.fired = true
		switch store.outcome {
		case "definite":
			return "", storage.ErrAccessDenied
		case "unknown-dropped":
			return "", storage.ErrUnknownOutcome
		case "unknown-landed":
			written, err := store.Storage.PutIfMatch(ctx, key, data, version)
			if err != nil {
				return "", err
			}

			return written, storage.ErrUnknownOutcome
		default:
			return "", fmt.Errorf("unknown test fault outcome %q", store.outcome)
		}
	}

	return store.Storage.PutIfMatch(ctx, key, data, version)
}

func faultTrialCommits(boundary, outcome string) bool {
	switch boundary {
	case "reservation":
		return outcome == "unknown-landed"
	case "state":
		return outcome == "unknown-landed"
	case "activation":
		return true
	default:
		return false
	}
}

func assertFaultTrialOutcome(
	t *testing.T,
	boundary, outcome string,
	desired []NamedRange,
	updated Pool,
	err error,
) {
	t.Helper()

	commits := faultTrialCommits(boundary, outcome)
	if commits {
		assertNoError(t, err)

		if !slices.Equal(updated.Ranges, desired) {
			t.Fatalf("updated ranges = %v, want %v", updated.Ranges, desired)
		}

		return
	}

	if err == nil {
		t.Fatal("fault trial unexpectedly succeeded")
	}
}
