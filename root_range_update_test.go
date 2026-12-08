// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"errors"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/appvia/ipam/internal/document"
	"github.com/appvia/ipam/storage/memory"
)

func TestRootRangeUpdateRegistryAC8AC9ReservesSourceUnionDestination(t *testing.T) {
	t.Parallel()

	base := memory.New()
	seedRootRangeUpdateRegistry(t, base,
		rootPoolRegistryEntry{
			PoolID: "root-a", Incarnation: "11111111111111111111111111111111", Family: 4,
			CIDRs: testPrefixes("10.0.0.0/24"), State: rootPoolStateActive,
		},
		rootPoolRegistryEntry{
			PoolID: "root-b", Incarnation: "22222222222222222222222222222222", Family: 4,
			CIDRs: testPrefixes("192.0.2.0/24"), State: rootPoolStateActive,
		},
		rootPoolRegistryEntry{
			PoolID: "root-v6", Incarnation: "33333333333333333333333333333333", Family: 6,
			CIDRs: testPrefixes("2001:db8::/32"), State: rootPoolStateActive,
		},
	)

	client := New(base, WithRand(fixedReader(7)), WithSleeper(noSleep))
	pool := poolDocument{Pool: Pool{
		ID: "root-a", Family: 4, CIDRs: testPrefixes("10.0.0.0/24"),
	}, Incarnation: "11111111111111111111111111111111"}

	update, err := client.reserveRootPoolRangeUpdate(t.Context(), pool, testPrefixes(
		"10.0.0.0/24", "192.0.2.0/25",
	))
	if !conflictReason(err, "overlap") {
		t.Fatalf("reserve overlapping destination error = %v, want overlap", err)
	}

	update, err = client.reserveRootPoolRangeUpdate(t.Context(), pool, testPrefixes(
		"10.0.0.0/24", "10.0.1.0/24",
	))
	assertNoError(t, err)

	registry := readRootRegistryForTest(t, base)

	entry := findRootRegistryEntry(t, registry, "root-a")
	if entry.State != rootPoolStateUpdating || entry.UpdateID != update.UpdateID ||
		!slices.Equal(entry.SourceCIDRs, update.SourceCIDRs) ||
		!slices.Equal(entry.DestinationCIDRs, update.DestinationCIDRs) {
		t.Fatalf("reserved registry entry = %#v, transaction = %#v", entry, update)
	}

	rootB := poolDocument{Pool: Pool{
		ID: "root-b", Family: 4, CIDRs: testPrefixes("192.0.2.0/24"),
	}, Incarnation: "22222222222222222222222222222222"}
	for _, destination := range []string{"10.0.0.128/25", "10.0.1.128/25"} {
		_, err = client.reserveRootPoolRangeUpdate(t.Context(), rootB, testPrefixes(
			"192.0.2.0/24", destination,
		))
		if !conflictReason(err, "overlap") {
			t.Fatalf("reserve against updating union %s error = %v, want overlap", destination, err)
		}
	}

	otherStore := memory.New()
	otherClient := New(otherStore, WithRand(fixedReader(8)), WithSleeper(noSleep))
	seedRootRangeUpdateRegistry(t, otherStore, rootPoolRegistryEntry{
		PoolID: "independent", Incarnation: "44444444444444444444444444444444", Family: 4,
		CIDRs: testPrefixes("203.0.113.0/24"), State: rootPoolStateActive,
	})

	_, err = otherClient.reserveRootPoolRangeUpdate(t.Context(), poolDocument{Pool: Pool{
		ID: "independent", Family: 4, CIDRs: testPrefixes("203.0.113.0/24"),
	}, Incarnation: "44444444444444444444444444444444"}, testPrefixes(
		"203.0.113.0/24", "192.0.2.0/24",
	))
	assertNoError(t, err)
}

func TestRootRangeUpdateRegistryAC42ExactOwnerRollbackAndActivation(t *testing.T) {
	t.Parallel()

	base := memory.New()
	seedRootRangeUpdateRegistry(t, base, rootPoolRegistryEntry{
		PoolID: "root", Incarnation: "11111111111111111111111111111111", Family: 4,
		CIDRs: testPrefixes("10.0.0.0/24"), State: rootPoolStateActive,
	})
	client := New(base, WithRand(fixedReader(9)), WithSleeper(noSleep))
	pool := poolDocument{Pool: Pool{ID: "root", Family: 4, CIDRs: testPrefixes("10.0.0.0/24")}, Incarnation: "11111111111111111111111111111111"}
	destination := testPrefixes("10.0.0.0/24", "10.0.1.0/24")

	update, err := client.reserveRootPoolRangeUpdate(t.Context(), pool, destination)
	assertNoError(t, err)
	assertNoError(t, client.rollbackRootPoolRangeUpdate(t.Context(), update))

	entry := findRootRegistryEntry(t, readRootRegistryForTest(t, base), "root")
	if entry.State != rootPoolStateActive || !slices.Equal(entry.CIDRs, update.SourceCIDRs) || entry.UpdateID != "" {
		t.Fatalf("rolled-back entry = %#v", entry)
	}

	update, err = New(base, WithRand(fixedReader(11)), WithSleeper(noSleep)).reserveRootPoolRangeUpdate(t.Context(), pool, destination)
	assertNoError(t, err)

	if update.UpdateID == entry.UpdateID {
		t.Fatal("retry reused the previous update ID")
	}

	foreign := update

	foreign.UpdateID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if err := client.activateRootPoolRangeUpdate(t.Context(), foreign); !errors.Is(err, ErrConflict) {
		t.Fatalf("foreign activation error = %v, want conflict", err)
	}

	assertNoError(t, client.activateRootPoolRangeUpdate(t.Context(), update))

	entry = findRootRegistryEntry(t, readRootRegistryForTest(t, base), "root")
	if entry.State != rootPoolStateActive || !slices.Equal(entry.CIDRs, destination) || entry.UpdateID != "" {
		t.Fatalf("activated entry = %#v", entry)
	}
}

func TestRootRangeUpdateRegistryAC42RejectsMissingRollbackOwner(t *testing.T) {
	base := memory.New()
	seedRootRangeUpdateRegistry(t, base)

	update := rootPoolRangeUpdate{
		PoolID: "root", Incarnation: "11111111111111111111111111111111", Family: 4,
		UpdateID:    "22222222222222222222222222222222",
		SourceCIDRs: testPrefixes("10.0.0.0/24"), DestinationCIDRs: testPrefixes("10.0.1.0/24"),
	}

	err := New(base).rollbackRootPoolRangeUpdate(t.Context(), update)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("rollback without an owner error = %v, want conflict", err)
	}
}

func TestRootRangeUpdateRegistryAC52RecoveryFencesBeforeRollbackOrCompletion(t *testing.T) {
	t.Parallel()

	for _, committed := range []bool{false, true} {
		name := "rollback"
		if committed {
			name = "complete"
		}

		t.Run(name, func(t *testing.T) {
			base := memory.New()
			pool := poolDocument{Pool: Pool{ID: "root", Family: 4, CIDRs: testPrefixes("10.0.0.0/24")}, Incarnation: "11111111111111111111111111111111"}
			destination := testPrefixes("10.0.0.0/24", "10.0.1.0/24")
			update := rootPoolRangeUpdate{
				PoolID: pool.ID, Incarnation: pool.Incarnation, Family: pool.Family,
				UpdateID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", SourceCIDRs: pool.CIDRs,
				DestinationCIDRs: destination,
			}
			seedRootRangeUpdateRegistry(t, base, rootPoolRegistryEntry{
				PoolID: pool.ID, Incarnation: pool.Incarnation, Family: pool.Family,
				CIDRs: slices.Clone(pool.CIDRs), State: rootPoolStateUpdating,
				UpdateID: update.UpdateID, SourceCIDRs: slices.Clone(pool.CIDRs),
				DestinationCIDRs: slices.Clone(destination),
			})

			state := reservationsDocument{
				PoolID: pool.ID, Incarnation: pool.Incarnation, SchemaVersion: document.SchemaVersionV4,
				Ranges: rangesFromPrefixes(pool.CIDRs), RangeRevision: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
				Allocations: map[string]Allocation{}, Released: map[netip.Prefix]time.Time{},
			}
			if committed {
				state.Ranges = rangesFromPrefixes(destination)
				state.RangeRevision = update.UpdateID
			}

			seedRootRangeState(t, base, state)
			client := New(base, WithRand(fixedReader(10)), WithSleeper(noSleep))
			assertNoError(t, client.recoverRootPoolRangeUpdate(t.Context(), update))

			storedState := readRootRangeState(t, base, pool.ID)
			if storedState.RangeRevision == update.UpdateID || storedState.RangeRevision == "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" {
				t.Fatalf("state revision was not fenced: %q", storedState.RangeRevision)
			}

			entry := findRootRegistryEntry(t, readRootRegistryForTest(t, base), pool.ID)

			want := pool.CIDRs
			if committed {
				want = destination
			}

			if entry.State != rootPoolStateActive || !slices.Equal(entry.CIDRs, want) || entry.UpdateID != "" {
				t.Fatalf("recovered registry entry = %#v, want active %v", entry, want)
			}
		})
	}
}

func TestRootRangeUpdateRegistryAC52RejectsUnstampedDestination(t *testing.T) {
	base := memory.New()
	pool := poolDocument{
		Pool:        Pool{ID: "root", Family: 4, CIDRs: testPrefixes("10.0.0.0/24")},
		Incarnation: "11111111111111111111111111111111",
	}
	destination := testPrefixes("10.0.1.0/24")
	update := rootPoolRangeUpdate{
		PoolID: pool.ID, Incarnation: pool.Incarnation, Family: pool.Family,
		UpdateID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", SourceCIDRs: pool.CIDRs,
		DestinationCIDRs: destination,
	}
	seedRootRangeUpdateRegistry(t, base, rootPoolRegistryEntry{
		PoolID: pool.ID, Incarnation: pool.Incarnation, Family: pool.Family,
		CIDRs: slices.Clone(pool.CIDRs), State: rootPoolStateUpdating,
		UpdateID: update.UpdateID, SourceCIDRs: slices.Clone(pool.CIDRs),
		DestinationCIDRs: slices.Clone(destination),
	})
	seedRootRangeState(t, base, reservationsDocument{
		PoolID: pool.ID, Incarnation: pool.Incarnation, SchemaVersion: document.SchemaVersionV4,
		Ranges: rangesFromPrefixes(destination), RangeRevision: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		Allocations: map[string]Allocation{}, Released: map[netip.Prefix]time.Time{},
	})

	err := New(base, WithRand(fixedReader(12))).recoverRootPoolRangeUpdate(t.Context(), update)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("recovery of unstamped destination error = %v, want conflict", err)
	}

	entry := findRootRegistryEntry(t, readRootRegistryForTest(t, base), pool.ID)
	if entry.State != rootPoolStateUpdating || entry.UpdateID != update.UpdateID {
		t.Fatalf("ambiguous recovery changed registry owner: %#v", entry)
	}
}
