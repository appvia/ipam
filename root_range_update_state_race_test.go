// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"sync"
	"testing"

	"github.com/appvia/ipam/storage"
)

type rangeStateCASGate struct {
	storage.Storage
	poolID     string
	wantRanges []netip.Prefix
	reached    chan struct{}
	resume     chan struct{}
	once       sync.Once
}

type allocationOutcome struct {
	allocation Allocation
	err        error
}

func newRangeStateCASGate(
	store storage.Storage, poolID string, wantRanges []netip.Prefix,
) *rangeStateCASGate {
	return &rangeStateCASGate{
		Storage:    store,
		poolID:     poolID,
		wantRanges: slices.Clone(wantRanges),
		reached:    make(chan struct{}),
		resume:     make(chan struct{}),
	}
}

func (store *rangeStateCASGate) PutIfMatch(
	ctx context.Context, key string, data []byte, version storage.Version,
) (storage.Version, error) {
	gate := key == allocationsKey(store.poolID)
	if gate && store.wantRanges != nil {
		state, err := decodeAllocationsDocument(data, store.poolID)
		if err != nil {
			return "", err
		}

		gate = slices.Equal(namedRangeCIDRs(state.Ranges), store.wantRanges)
	}

	if gate {
		store.once.Do(func() {
			close(store.reached)

			select {
			case <-store.resume:
			case <-ctx.Done():
			}
		})
	}

	return store.Storage.PutIfMatch(ctx, key, data, version)
}

func TestRangeUpdateAllocationRaceAC39AC42PreservesCompleteState(t *testing.T) {
	for trial := range 100 {
		fixture := newRootRangeUpdateFixture(t, 4)
		desired := withoutRangeCIDR(fixture.root.Ranges, "192.0.2.0/24")
		updateStore := newRangeStateCASGate(fixture.store, fixture.root.ID, namedRangeCIDRs(desired))
		allocationStore := newRangeStateCASGate(fixture.store, fixture.root.ID, nil)
		updateResult := make(chan error, 1)
		allocationResult := make(chan allocationOutcome, 1)
		allocationID := "01900000-0000-7000-8000-000000000003"

		go func() {
			_, err := New(
				updateStore, withoutPoolLocks(), WithMaxAttempts(8), WithRand(fixedReader(byte(trial+1))),
				WithSleeper(yieldSleeper),
			).UpdatePoolRanges(t.Context(), fixture.root.ID, desired)
			updateResult <- err
		}()

		<-updateStore.reached

		go func() {
			allocation, err := New(
				allocationStore, withoutPoolLocks(), WithMaxAttempts(8), WithSleeper(yieldSleeper),
			).Allocate(t.Context(), fixture.root.ID, AllocationSpec{
				ID: allocationID, CIDR: netip.MustParsePrefix("192.0.2.0/24"),
			})
			allocationResult <- allocationOutcome{allocation: allocation, err: err}
		}()

		<-allocationStore.reached

		var updateFirst bool
		if trial%2 == 0 {
			updateFirst = true

			close(updateStore.resume)

			assertNoError(t, <-updateResult)
			close(allocationStore.resume)
		} else {
			close(allocationStore.resume)

			outcome := <-allocationResult
			assertNoError(t, outcome.err)

			close(updateStore.resume)
		}

		if updateFirst {
			outcome := <-allocationResult
			if !errors.Is(outcome.err, ErrInvalidCIDR) {
				t.Fatalf("trial %d allocation error = %v, want invalid CIDR", trial, outcome.err)
			}
		} else {
			if err := <-updateResult; !conflictReason(err, "contention") {
				t.Fatalf("trial %d update error = %v, want contention", trial, err)
			}
		}

		assertRangeStateUsesContained(t, fixture.store, fixture.root.ID)
	}
}

func TestRangeUpdateChildRaceAC40AC42PreservesCarveOutAssociation(t *testing.T) {
	for trial := range 100 {
		fixture := newRootRangeUpdateFixture(t, 4)
		desired := withoutRangeCIDR(fixture.root.Ranges, "192.0.2.0/24")
		updateStore := newRangeStateCASGate(fixture.store, fixture.root.ID, namedRangeCIDRs(desired))
		childStore := newRangeStateCASGate(fixture.store, fixture.root.ID, nil)
		updateResult := make(chan error, 1)
		childResult := make(chan error, 1)
		childID := "race-child"

		go func() {
			_, err := New(
				updateStore, withoutPoolLocks(), WithMaxAttempts(8), WithRand(fixedReader(byte(trial+1))),
				WithSleeper(yieldSleeper),
			).UpdatePoolRanges(t.Context(), fixture.root.ID, desired)
			updateResult <- err
		}()

		<-updateStore.reached

		go func() {
			_, err := New(
				childStore, withoutPoolLocks(), WithMaxAttempts(8), WithSleeper(yieldSleeper),
			).CreatePool(t.Context(), PoolSpec{
				ID: childID, ParentPool: fixture.root.ID,
				Request: Request{Kind: RequestExplicit, CIDR: netip.MustParsePrefix("192.0.2.0/24")},
			})
			childResult <- err
		}()

		<-childStore.reached

		if trial%2 == 0 {
			close(updateStore.resume)
			assertNoError(t, <-updateResult)
			close(childStore.resume)

			if err := <-childResult; !errors.Is(err, ErrInvalidCIDR) {
				t.Fatalf("trial %d child error = %v, want invalid CIDR", trial, err)
			}

			if _, err := fixture.client.GetPool(t.Context(), childID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("trial %d child lookup error = %v, want not found", trial, err)
			}

			assertRangeStateUsesContained(t, fixture.store, fixture.root.ID)

			continue
		} else {
			close(childStore.resume)
			assertNoError(t, <-childResult)
			close(updateStore.resume)

			if err := <-updateResult; !conflictReason(err, "contention") {
				t.Fatalf("trial %d update error = %v, want contention", trial, err)
			}
		}

		child, err := fixture.client.GetPool(t.Context(), childID)
		assertNoError(t, err)
		carveOut, err := fixture.client.GetAllocation(t.Context(), fixture.root.ID, child.Parent.AllocationID)
		assertNoError(t, err)

		if !slices.Equal(child.CIDRs, []netip.Prefix{carveOut.CIDR}) {
			t.Fatalf("trial %d child CIDRs = %v, carve-out = %s", trial, child.CIDRs, carveOut.CIDR)
		}

		assertRangeStateUsesContained(t, fixture.store, fixture.root.ID)
	}
}

func TestRangeUpdateSamePoolRaceAC42FencesStaleCompleteSet(t *testing.T) {
	for trial := range 100 {
		fixture := newRootRangeUpdateFixture(t, 4)
		stale := append(
			withoutRangeCIDR(fixture.root.Ranges, "192.0.2.0/24"),
			namedRange("stale-addition", "198.51.100.0/24"),
		)
		winner := append(
			withoutRangeCIDR(fixture.root.Ranges, "192.0.2.0/24"),
			namedRange("winner-addition", "203.0.113.0/24"),
		)
		staleStore := newRangeStateCASGate(fixture.store, fixture.root.ID, namedRangeCIDRs(stale))
		winnerStore := newRangeStateCASGate(fixture.store, fixture.root.ID, namedRangeCIDRs(winner))
		staleResult := make(chan error, 1)
		winnerResult := make(chan error, 1)

		go func() {
			_, err := New(
				staleStore, withoutPoolLocks(), WithMaxAttempts(8), WithRand(fixedReader(byte(trial+1))),
				WithSleeper(yieldSleeper),
			).UpdatePoolRanges(t.Context(), fixture.root.ID, stale)
			staleResult <- err
		}()

		<-staleStore.reached

		go func() {
			_, err := New(
				winnerStore, withoutPoolLocks(), WithMaxAttempts(8), WithRand(fixedReader(byte(trial+101))),
				WithSleeper(yieldSleeper),
			).UpdatePoolRanges(t.Context(), fixture.root.ID, winner)
			winnerResult <- err
		}()

		<-winnerStore.reached

		close(staleStore.resume)

		if err := <-staleResult; !conflictReason(err, "contention") {
			t.Fatalf("trial %d stale update error = %v, want contention", trial, err)
		}

		close(winnerStore.resume)
		assertNoError(t, <-winnerResult)

		stored := readRootRangeState(t, fixture.store, fixture.root.ID)
		if !slices.Equal(stored.Ranges, winner) {
			t.Fatalf("trial %d final ranges = %v, want %v", trial, stored.Ranges, winner)
		}

		assertRangeStateUsesContained(t, fixture.store, fixture.root.ID)
	}
}

func assertRangeStateUsesContained(t *testing.T, store storage.Storage, poolID string) {
	t.Helper()

	state := readRootRangeState(t, store, poolID)
	for id, allocation := range state.Allocations {
		if !insidePool(namedRangeCIDRs(state.Ranges), allocation.CIDR) {
			t.Fatalf("allocation %q CIDR %s is outside ranges %v", id, allocation.CIDR, state.Ranges)
		}
	}
}
