// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"fmt"
	"testing"

	"github.com/appvia/ipam/storage/memory"
)

func TestRootRangeUpdateRegistryAC41ConcurrentOverlapHasOneReservationWinner(t *testing.T) {
	for trial := range 100 {
		base := memory.New()
		seedRootRangeUpdateRegistry(t, base,
			rootPoolRegistryEntry{
				PoolID: "root-a", Incarnation: "11111111111111111111111111111111", Family: 4,
				CIDRs: testPrefixes("10.0.0.0/24"), State: rootPoolStateActive,
			},
			rootPoolRegistryEntry{
				PoolID: "root-b", Incarnation: "22222222222222222222222222222222", Family: 4,
				CIDRs: testPrefixes("10.0.1.0/24"), State: rootPoolStateActive,
			},
		)

		store := newRootRegistryPairBarrierStore(base)
		results := make(chan error, 2)

		for index, pool := range []poolDocument{
			{Pool: Pool{ID: "root-a", Family: 4, CIDRs: testPrefixes("10.0.0.0/24")}, Incarnation: "11111111111111111111111111111111"},
			{Pool: Pool{ID: "root-b", Family: 4, CIDRs: testPrefixes("10.0.1.0/24")}, Incarnation: "22222222222222222222222222222222"},
		} {
			go func(index int, pool poolDocument) {
				client := New(store, withoutPoolLocks(), WithMaxAttempts(8), WithRand(fixedReader(byte(index+1))), WithSleeper(noSleep))

				_, err := client.reserveRootPoolRangeUpdate(t.Context(), pool, testPrefixes(
					pool.CIDRs[0].String(), "192.0.2.0/25",
				))
				results <- err
			}(index, pool)
		}

		successes := 0

		for range 2 {
			err := <-results
			if err == nil {
				successes++

				continue
			}

			if !conflictReason(err, "overlap") && !conflictReason(err, "contention") {
				t.Fatalf("trial %d reservation error = %v, want overlap or contention", trial, err)
			}
		}

		if successes != 1 {
			t.Fatalf("trial %d reservation successes = %d, want 1", trial, successes)
		}
	}
}

func TestRootRangeUpdateRegistryAC42ConcurrentSameRootHasOneOwner(t *testing.T) {
	for trial := range 100 {
		base := memory.New()
		seedRootRangeUpdateRegistry(t, base, rootPoolRegistryEntry{
			PoolID: "root", Incarnation: "11111111111111111111111111111111", Family: 4,
			CIDRs: testPrefixes("10.0.0.0/24"), State: rootPoolStateActive,
		})
		store := newRootRegistryPairBarrierStore(base)
		pool := poolDocument{
			Pool:        Pool{ID: "root", Family: 4, CIDRs: testPrefixes("10.0.0.0/24")},
			Incarnation: "11111111111111111111111111111111",
		}
		results := make(chan error, 2)

		for index := range 2 {
			go func(index int) {
				client := New(store, withoutPoolLocks(), WithMaxAttempts(2), WithRand(fixedReader(byte(index+1))), WithSleeper(noSleep))

				_, err := client.reserveRootPoolRangeUpdate(t.Context(), pool, testPrefixes(
					"10.0.0.0/24", fmt.Sprintf("10.0.%d.0/24", index+1),
				))
				results <- err
			}(index)
		}

		successes := 0

		for range 2 {
			err := <-results
			if err == nil {
				successes++

				continue
			}

			if !conflictReason(err, "contention") {
				t.Fatalf("trial %d same-root reservation error = %v, want contention", trial, err)
			}
		}

		if successes != 1 {
			t.Fatalf("trial %d same-root reservation successes = %d, want 1", trial, successes)
		}
	}
}
