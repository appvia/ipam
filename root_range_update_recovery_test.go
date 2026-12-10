// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"bytes"
	"errors"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/appvia/ipam/internal/document"
	"github.com/appvia/ipam/storage"
	"github.com/appvia/ipam/storage/memory"
)

func TestRootRangeUpdateRegistryAC52RecoveryFencesBeforeRollbackOrCompletion(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name                string
		stateWriteLands     bool
		interruptState      bool
		interruptActivation bool
		wantDestination     bool
	}{
		{
			name: "fault before state commit", interruptState: true,
		},
		{
			name: "unknown outcome after state commit", stateWriteLands: true,
			interruptState: true, wantDestination: true,
		},
		{
			name: "fault during registry activation", stateWriteLands: true,
			interruptActivation: true, wantDestination: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			base := memory.New()
			pool := poolDocument{Pool: Pool{ID: "root", Family: 4, CIDRs: testPrefixes("10.0.0.0/24")}, Incarnation: "11111111111111111111111111111111"}
			destination := testPrefixes("10.0.0.0/24", "10.0.1.0/24")

			seedRootRangeUpdateRegistry(t, base, rootPoolRegistryEntry{
				PoolID: pool.ID, Incarnation: pool.Incarnation, Family: pool.Family,
				CIDRs: slices.Clone(pool.CIDRs), State: rootPoolStateActive,
			})

			seedRootRangeState(t, base, reservationsDocument{
				PoolID: pool.ID, Incarnation: pool.Incarnation, SchemaVersion: document.SchemaVersionV4,
				Ranges: rangesFromPrefixes(pool.CIDRs), RangeRevision: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
				Allocations: map[string]Allocation{}, Released: map[netip.Prefix]time.Time{},
			})

			faults := newRootRangeUpdateFaultStore(base, pool.ID)
			client := New(faults, WithRand(fixedReader(10)), WithMaxAttempts(1), WithSleeper(noSleep))
			update, err := client.reserveRootPoolRangeUpdate(t.Context(), pool, destination)
			assertNoError(t, err)

			if test.interruptState {
				faults.failNextPut(allocationsKey(pool.ID), test.stateWriteLands)
			}

			err = commitRootRangeUpdateState(t, faults, update)
			if test.interruptState {
				if !errors.Is(err, storage.ErrUnknownOutcome) {
					t.Fatalf("state commit error = %v, want unknown outcome", err)
				}
			} else {
				assertNoError(t, err)
			}

			if test.interruptActivation {
				faults.failNextPut(rootPoolRegistryKey, false)

				err = client.activateRootPoolRangeUpdate(t.Context(), update)
				if err == nil {
					t.Fatal("registry activation unexpectedly succeeded")
				}
			}

			recoverer := New(faults, WithRand(fixedReader(11)), WithMaxAttempts(1), WithSleeper(noSleep))
			assertNoError(t, recoverer.recoverRootPoolRangeUpdate(t.Context(), update))

			if !faults.faultInjected() {
				t.Fatal("expected fault was not injected")
			}

			if writes := faults.stateRevisionWrites(update.UpdateID); writes != 1 {
				t.Fatalf("state CAS attempts under update ID = %d, want exactly 1", writes)
			}

			storedState := readRootRangeState(t, base, pool.ID)
			if storedState.RangeRevision == update.UpdateID || storedState.RangeRevision == "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" {
				t.Fatalf("state revision was not fenced: %q", storedState.RangeRevision)
			}

			entry := findRootRegistryEntry(t, readRootRegistryForTest(t, base), pool.ID)

			want := pool.CIDRs
			if test.wantDestination {
				want = destination
			}

			if !slices.Equal(namedRangeCIDRs(storedState.Ranges), want) {
				t.Fatalf("recovered state ranges = %v, want %v", namedRangeCIDRs(storedState.Ranges), want)
			}

			if entry.State != rootPoolStateActive || !slices.Equal(entry.CIDRs, want) || entry.UpdateID != "" {
				t.Fatalf("recovered registry entry = %#v, want active %v", entry, want)
			}
		})
	}
}

func TestDiagnoseRootPoolsAC52RecoversAbandonedRangeUpdate(t *testing.T) {
	for _, committed := range []bool{false, true} {
		name := "source"
		if committed {
			name = "destination"
		}

		t.Run(name, func(t *testing.T) {
			fixture := newRootRangeUpdateFixture(t, 4)
			pool, _, _, err := fixture.client.readPoolState(
				t.Context(), "seed abandoned range update", fixture.root.ID,
			)
			assertNoError(t, err)

			destination := append(
				slices.Clone(fixture.root.Ranges), namedRange("addition", "198.51.100.0/24"),
			)
			update, err := fixture.client.reserveRootPoolRangeUpdate(
				t.Context(), pool, namedRangeCIDRs(destination),
			)
			assertNoError(t, err)

			if committed {
				assertNoError(t, commitRootRangeUpdateState(t, fixture.store, update))
			}

			diagnostics, err := fixture.client.DiagnoseRootPools(t.Context())
			assertNoError(t, err)

			if len(diagnostics) != 0 {
				t.Fatalf("diagnostics after recovery = %+v, want none", diagnostics)
			}

			want := pool.CIDRs
			if committed {
				want = namedRangeCIDRs(destination)
			}

			state := readRootRangeState(t, fixture.store, fixture.root.ID)
			if !slices.Equal(namedRangeCIDRs(state.Ranges), want) {
				t.Fatalf("state ranges = %v, want %v", namedRangeCIDRs(state.Ranges), want)
			}

			entry := findRootRegistryEntry(t, readRootRegistryForTest(t, fixture.store), fixture.root.ID)
			if entry.State != rootPoolStateActive || !slices.Equal(entry.CIDRs, want) || entry.UpdateID != "" {
				t.Fatalf("registry after diagnosis = %#v, want active %v", entry, want)
			}
		})
	}
}

func TestRootRangeUpdateRecoveryAC52FailedFenceRemainsUpdating(t *testing.T) {
	base := memory.New()
	pool := poolDocument{
		Pool:        Pool{ID: "root", Family: 4, CIDRs: testPrefixes("10.0.0.0/24")},
		Incarnation: "11111111111111111111111111111111",
	}
	seedRootRangeUpdateRegistry(t, base, rootPoolRegistryEntry{
		PoolID: pool.ID, Incarnation: pool.Incarnation, Family: pool.Family,
		CIDRs: slices.Clone(pool.CIDRs), State: rootPoolStateActive,
	})
	seedRootRangeState(t, base, reservationsDocument{
		PoolID: pool.ID, Incarnation: pool.Incarnation, SchemaVersion: document.SchemaVersionV4,
		Ranges: rangesFromPrefixes(pool.CIDRs), RangeRevision: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		Allocations: map[string]Allocation{}, Released: map[netip.Prefix]time.Time{},
	})

	client := New(base, WithRand(fixedReader(17)), WithSleeper(noSleep))
	update, err := client.reserveRootPoolRangeUpdate(
		t.Context(), pool, testPrefixes("10.0.0.0/24", "10.0.1.0/24"),
	)
	assertNoError(t, err)
	stateBefore := storedBytes(t, base, allocationsKey(pool.ID))
	faults := newRootRangeUpdateFaultStore(base, pool.ID)
	faults.failNextPut(allocationsKey(pool.ID), false)

	err = New(faults, WithRand(fixedReader(18)), WithMaxAttempts(1), WithSleeper(noSleep)).
		recoverRootPoolRangeUpdate(t.Context(), update)
	if err == nil || !conflictReason(err, "contention") {
		t.Fatalf("failed fence error = %v, want contention", err)
	}

	if !bytes.Equal(storedBytes(t, base, allocationsKey(pool.ID)), stateBefore) {
		t.Fatal("failed fence changed allocation state")
	}

	entry := findRootRegistryEntry(t, readRootRegistryForTest(t, base), pool.ID)
	if entry.State != rootPoolStateUpdating || entry.UpdateID != update.UpdateID {
		t.Fatalf("failed fence changed registry owner: %#v", entry)
	}
}
