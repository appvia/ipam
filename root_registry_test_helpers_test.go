// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"fmt"
	"net/netip"
	"sync"

	"github.com/appvia/ipam/storage"
)

func addTestRegistryEntry(poolID string) func(*rootPoolRegistry) (bool, error) {
	return func(registry *rootPoolRegistry) (bool, error) {
		for _, entry := range registry.Roots {
			if entry.PoolID == poolID {
				return false, fmt.Errorf("entry %q already exists", poolID)
			}
		}

		registry.Roots = append(registry.Roots, rootPoolRegistryEntry{
			PoolID: poolID, Incarnation: "11111111111111111111111111111111", Family: 4,
			CIDRs: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}, State: rootPoolStatePending,
		})

		return true, nil
	}
}

type staleRootRegistryStore struct {
	storage.Storage
	once         sync.Once
	registryPuts atomicCounter
}

func (store *staleRootRegistryStore) PutIfMatch(
	ctx context.Context,
	key string,
	data []byte,
	version storage.Version,
) (storage.Version, error) {
	stale := false

	var raceErr error

	store.once.Do(func() {
		stale = true

		_, currentVersion, err := store.Get(ctx, key)
		if err != nil {
			raceErr = err

			return
		}

		concurrent, err := encodeRootPoolRegistry(rootPoolRegistry{Roots: []rootPoolRegistryEntry{
			{
				PoolID: "existing", Incarnation: "00000000000000000000000000000000", Family: 4,
				CIDRs: []netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")}, State: rootPoolStateActive,
			},
			{
				PoolID: "concurrent", Incarnation: "22222222222222222222222222222222", Family: 4,
				CIDRs: []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24")}, State: rootPoolStateActive,
			},
		}})
		if err != nil {
			raceErr = err

			return
		}

		_, raceErr = store.Storage.PutIfMatch(ctx, key, concurrent, currentVersion)
	})

	if stale {
		store.registryPuts.Add(1)

		if raceErr != nil {
			return "", raceErr
		}

		return "", storage.ErrPreconditionFailed
	}

	store.registryPuts.Add(1)

	return store.Storage.PutIfMatch(ctx, key, data, version)
}

type unknownRootRegistryStore struct {
	storage.Storage
	once              sync.Once
	landUnknownCreate bool
	creates           atomicCounter
	gets              atomicCounter
}

func (store *unknownRootRegistryStore) Get(
	ctx context.Context,
	key string,
) ([]byte, storage.Version, error) {
	if key == rootPoolRegistryKey {
		store.gets.Add(1)
	}

	return store.Storage.Get(ctx, key)
}

func (store *unknownRootRegistryStore) CreateIfAbsent(
	ctx context.Context,
	key string,
	data []byte,
) (storage.Version, error) {
	if key != rootPoolRegistryKey {
		return store.Storage.CreateIfAbsent(ctx, key, data)
	}

	store.creates.Add(1)

	unknown := false

	store.once.Do(func() { unknown = true })

	if unknown {
		if store.landUnknownCreate {
			if _, err := store.Storage.CreateIfAbsent(ctx, key, data); err != nil {
				return "", err
			}
		}

		return "", storage.ErrUnknownOutcome
	}

	return store.Storage.CreateIfAbsent(ctx, key, data)
}

type unknownPutRootRegistryStore struct {
	storage.Storage
	once           sync.Once
	landUnknownPut bool
	puts           atomicCounter
	gets           atomicCounter
}

func (store *unknownPutRootRegistryStore) Get(
	ctx context.Context,
	key string,
) ([]byte, storage.Version, error) {
	if key == rootPoolRegistryKey {
		store.gets.Add(1)
	}

	return store.Storage.Get(ctx, key)
}

func (store *unknownPutRootRegistryStore) PutIfMatch(
	ctx context.Context,
	key string,
	data []byte,
	version storage.Version,
) (storage.Version, error) {
	if key != rootPoolRegistryKey {
		return store.Storage.PutIfMatch(ctx, key, data, version)
	}

	store.puts.Add(1)

	unknown := false

	store.once.Do(func() { unknown = true })

	if unknown {
		if store.landUnknownPut {
			if _, err := store.Storage.PutIfMatch(ctx, key, data, version); err != nil {
				return "", err
			}
		}

		return "", storage.ErrUnknownOutcome
	}

	return store.Storage.PutIfMatch(ctx, key, data, version)
}

type atomicCounter struct {
	mu    sync.Mutex
	count int
}

func (counter *atomicCounter) Add(delta int) {
	counter.mu.Lock()
	defer counter.mu.Unlock()

	counter.count += delta
}

func (counter *atomicCounter) Load() int {
	counter.mu.Lock()
	defer counter.mu.Unlock()

	return counter.count
}
