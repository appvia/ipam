// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"errors"
	"fmt"
	"net/netip"
	"testing"

	"github.com/appvia/ipam/storage/memory"
)

const ac5ConcurrentTrials = 1000

func TestCreateRootPoolAC5ConcurrentOverlapsAreExclusive(t *testing.T) {
	tests := []struct {
		name     string
		prepare  func(t *testing.T, store *memory.Store)
		firstCID string
	}{
		{
			name:     "legacy allocation state",
			firstCID: "10.0.0.0/24",
		},
		{
			name: "migrated allocation state",
			prepare: func(t *testing.T, store *memory.Store) {
				mustCreatePool(t, New(store, WithSleeper(noSleep)), "seed", "198.51.100.0/24")
				_, err := New(store, WithSleeper(noSleep)).MigrateAllocations(t.Context())
				assertNoError(t, err)
			},
			firstCID: "10.0.0.0/24",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for trial := range ac5ConcurrentTrials {
				base := memory.New()
				if test.prepare != nil {
					test.prepare(t, base)
				}

				store := newRootRegistryPairBarrierStore(base)
				result := make(chan error, 2)
				specs := []PoolSpec{
					{ID: "proposal-a", CIDRs: []netip.Prefix{netip.MustParsePrefix(test.firstCID)}},
					{ID: "proposal-b", CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.128/25")}},
				}

				for index, spec := range specs {
					go func() {
						_, err := New(
							store,
							withoutPoolLocks(),
							WithMaxAttempts(8),
							WithRand(fixedReader(byte(index+1))),
							WithSleeper(noSleep),
						).CreatePool(t.Context(), spec)
						result <- err
					}()
				}

				successes := 0

				for range specs {
					err := <-result
					if err == nil {
						successes++

						continue
					}

					if !conflictReason(err, "overlap") && !conflictReason(err, "contention") {
						t.Fatalf("trial %d loser error = %v, want overlap or contention", trial, err)
					}
				}

				if successes != 1 {
					t.Fatalf("trial %d successes = %d, want exactly 1", trial, successes)
				}

				usable := 0

				for _, spec := range specs {
					documents, err := New(base).readPoolDocuments(t.Context(), spec.ID)
					assertNoError(t, err)

					if documents.usable() {
						usable++
					}
				}

				if usable != 1 {
					t.Fatalf("trial %d usable proposed roots = %d, want exactly 1", trial, usable)
				}

				registry := readRootRegistryForTest(t, base)
				claims := 0

				for _, entry := range registry.Roots {
					if entry.PoolID == "proposal-a" || entry.PoolID == "proposal-b" {
						claims++

						if entry.State != rootPoolStateActive {
							t.Fatalf("trial %d winning claim state = %q, want active", trial, entry.State)
						}
					}
				}

				if claims != 1 {
					t.Fatalf("trial %d reservation winners = %d, want exactly 1", trial, claims)
				}
			}
		})
	}
}

func TestCreateRootPoolAC5RereadsUnknownOutcomes(t *testing.T) {
	tests := []struct {
		name       string
		operation  string
		key        string
		occurrence int
		prepare    func(t *testing.T, store *memory.Store)
	}{
		{
			name:       "registry create",
			operation:  "create",
			key:        rootPoolRegistryKey,
			occurrence: 1,
		},
		{
			name:       "registry update",
			operation:  "put",
			key:        rootPoolRegistryKey,
			occurrence: 1,
			prepare: func(t *testing.T, store *memory.Store) {
				mustCreatePool(t, New(store, WithSleeper(noSleep)), "seed", "198.51.100.0/24")
			},
		},
		{
			name:       "pool state publication",
			operation:  "create",
			key:        reservationsKey("root"),
			occurrence: 1,
		},
		{
			name:       "pool definition publication",
			operation:  "create",
			key:        poolKey("root"),
			occurrence: 1,
		},
		{
			name:       "activation",
			operation:  "put",
			key:        rootPoolRegistryKey,
			occurrence: 1,
		},
	}

	for _, test := range tests {
		for _, land := range []bool{false, true} {
			name := fmt.Sprintf("%s/write-landed-%t", test.name, land)
			t.Run(name, func(t *testing.T) {
				base := memory.New()
				if test.prepare != nil {
					test.prepare(t, base)
				}

				fault := &unknownRootCreateStore{
					Storage:    base,
					operation:  test.operation,
					key:        test.key,
					occurrence: test.occurrence,
					land:       land,
				}
				pool, err := New(
					fault,
					withoutPoolLocks(),
					WithMaxAttempts(8),
					WithSleeper(noSleep),
				).CreatePool(t.Context(), PoolSpec{
					ID:    "root",
					CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24")},
				})
				assertNoError(t, err)

				if pool.ID != "root" {
					t.Fatalf("created pool ID = %q, want root", pool.ID)
				}

				assertUsableRootRegistryEntry(t, base, pool.ID, pool.Family, pool.CIDRs)

				if fault.fired.Load() == 0 {
					t.Fatal("unknown-outcome fault was not injected")
				}

				if fault.readsAfterFault.Load() == 0 {
					t.Fatal("unknown-outcome write was not reread")
				}
			})
		}
	}
}

func TestCreateRootPoolAC5RecognisesSupersededOwnedReservation(t *testing.T) {
	base := memory.New()
	mustCreatePool(t, New(base, WithSleeper(noSleep)), "seed", "198.51.100.0/24")
	fault := &unknownRootCreateStore{
		Storage:          base,
		operation:        "put",
		key:              rootPoolRegistryKey,
		occurrence:       1,
		land:             true,
		supersedePending: true,
	}

	pool, err := New(fault, withoutPoolLocks(), WithMaxAttempts(2), WithSleeper(noSleep)).CreatePool(
		t.Context(),
		PoolSpec{ID: "root", CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24")}},
	)
	assertNoError(t, err)
	assertUsableRootRegistryEntry(t, base, pool.ID, pool.Family, pool.CIDRs)
	assertRegistryPoolIDs(t, base, "concurrent", "root", "seed")
}

func TestCreateRootPoolAC5CompensationPreservesReplacementIncarnation(t *testing.T) {
	base := memory.New()
	replacement := "22222222222222222222222222222222"
	fault := &unknownRootCreateStore{
		Storage:                   base,
		operation:                 "create",
		key:                       reservationsKey("root"),
		occurrence:                1,
		replacePendingIncarnation: replacement,
	}

	_, err := New(fault, withoutPoolLocks(), WithMaxAttempts(2), WithSleeper(noSleep)).CreatePool(
		t.Context(),
		PoolSpec{ID: "root", CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24")}},
	)
	if err == nil {
		t.Fatal("CreatePool() error = nil, want retryable contention for replacement claim")
	}

	if !conflictReason(err, "contention") {
		t.Fatalf("CreatePool() error = %v, want contention", err)
	}

	registry := readRootRegistryForTest(t, base)
	if len(registry.Roots) != 1 || registry.Roots[0].PoolID != "root" ||
		registry.Roots[0].Incarnation != replacement || registry.Roots[0].State != rootPoolStatePending {
		t.Fatalf("registry after cleanup = %#v, want replacement pending incarnation", registry.Roots)
	}

	assertRootPoolAbsent(t, base, "root")
}

func TestCreateRootPoolAC5CompensationJoinsCleanupError(t *testing.T) {
	publicationErr := errors.New("pool state publication failed")
	cleanupErr := errors.New("pending claim cleanup failed")
	store := &rootCreateCleanupFailureStore{
		Storage:        memory.New(),
		publicationErr: publicationErr,
		cleanupErr:     cleanupErr,
	}

	_, err := New(store, withoutPoolLocks(), WithSleeper(noSleep)).CreatePool(
		t.Context(),
		PoolSpec{ID: "root", CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24")}},
	)
	if !errors.Is(err, publicationErr) || !errors.Is(err, cleanupErr) {
		t.Fatalf("CreatePool() error = %v, want publication and cleanup errors", err)
	}
}
