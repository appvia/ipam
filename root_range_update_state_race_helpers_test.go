// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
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

func assertRangeStateUsesContained(t *testing.T, store storage.Storage, poolID string) {
	t.Helper()

	state := readRootRangeState(t, store, poolID)
	for id, allocation := range state.Allocations {
		if !insidePool(namedRangeCIDRs(state.Ranges), allocation.CIDR) {
			t.Fatalf("allocation %q CIDR %s is outside ranges %v", id, allocation.CIDR, state.Ranges)
		}
	}
}
