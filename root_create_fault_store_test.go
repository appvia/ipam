// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"net/netip"
	"sync"

	"github.com/appvia/ipam/storage"
)

type rootRegistryPairBarrierStore struct {
	storage.Storage
	mu      sync.Mutex
	writes  int
	release chan struct{}
}

func newRootRegistryPairBarrierStore(base storage.Storage) *rootRegistryPairBarrierStore {
	return &rootRegistryPairBarrierStore{Storage: base, release: make(chan struct{})}
}

func (store *rootRegistryPairBarrierStore) waitForPair(ctx context.Context, key string) {
	if key != rootPoolRegistryKey {
		return
	}

	store.mu.Lock()
	if store.writes >= 2 {
		store.mu.Unlock()

		return
	}

	store.writes++
	if store.writes == 2 {
		close(store.release)
	}

	release := store.release
	store.mu.Unlock()

	select {
	case <-release:
	case <-ctx.Done():
	}
}

func (store *rootRegistryPairBarrierStore) CreateIfAbsent(
	ctx context.Context, key string, data []byte,
) (storage.Version, error) {
	store.waitForPair(ctx, key)

	return store.Storage.CreateIfAbsent(ctx, key, data)
}

func (store *rootRegistryPairBarrierStore) PutIfMatch(
	ctx context.Context, key string, data []byte, version storage.Version,
) (storage.Version, error) {
	store.waitForPair(ctx, key)

	return store.Storage.PutIfMatch(ctx, key, data, version)
}

type unknownRootCreateStore struct {
	storage.Storage
	operation                 string
	key                       string
	occurrence                int
	land                      bool
	replacePendingIncarnation string
	supersedePending          bool

	mu              sync.Mutex
	faultCandidates int
	fired           atomicCounter
	readsAfterFault atomicCounter
}

func (store *unknownRootCreateStore) Get(
	ctx context.Context, key string,
) ([]byte, storage.Version, error) {
	if key == store.key && store.fired.Load() > 0 {
		store.readsAfterFault.Add(1)
	}

	return store.Storage.Get(ctx, key)
}

func (store *unknownRootCreateStore) inject(
	ctx context.Context, operation, key string, apply func() (storage.Version, error),
) (storage.Version, error) {
	if operation != store.operation || key != store.key || store.fired.Load() > 0 {
		return apply()
	}

	store.mu.Lock()
	store.faultCandidates++
	inject := store.faultCandidates == store.occurrence
	store.mu.Unlock()

	if !inject {
		return apply()
	}

	store.fired.Add(1)

	if store.replacePendingIncarnation != "" {
		data, version, err := store.Storage.Get(ctx, rootPoolRegistryKey)
		if err != nil {
			return "", err
		}

		registry, err := decodeRootPoolRegistry(data)
		if err != nil {
			return "", err
		}

		for index := range registry.Roots {
			if registry.Roots[index].PoolID == "root" {
				registry.Roots[index].Incarnation = store.replacePendingIncarnation
			}
		}

		data, err = encodeRootPoolRegistry(registry)
		if err != nil {
			return "", err
		}

		if _, err = store.Storage.PutIfMatch(ctx, rootPoolRegistryKey, data, version); err != nil {
			return "", err
		}
	}

	if store.land {
		if _, err := apply(); err != nil {
			return "", err
		}
	}

	if store.supersedePending {
		data, version, err := store.Storage.Get(ctx, rootPoolRegistryKey)
		if err != nil {
			return "", err
		}

		registry, err := decodeRootPoolRegistry(data)
		if err != nil {
			return "", err
		}

		registry.Roots = append(registry.Roots, rootPoolRegistryEntry{
			PoolID:      "concurrent",
			Incarnation: "33333333333333333333333333333333",
			Family:      4,
			CIDRs:       []netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")},
			State:       rootPoolStateActive,
		})

		data, err = encodeRootPoolRegistry(registry)
		if err != nil {
			return "", err
		}

		if _, err = store.Storage.PutIfMatch(ctx, rootPoolRegistryKey, data, version); err != nil {
			return "", err
		}
	}

	return "", storage.ErrUnknownOutcome
}

func (store *unknownRootCreateStore) CreateIfAbsent(
	ctx context.Context, key string, data []byte,
) (storage.Version, error) {
	return store.inject(ctx, "create", key, func() (storage.Version, error) {
		return store.Storage.CreateIfAbsent(ctx, key, data)
	})
}

func (store *unknownRootCreateStore) PutIfMatch(
	ctx context.Context, key string, data []byte, version storage.Version,
) (storage.Version, error) {
	return store.inject(ctx, "put", key, func() (storage.Version, error) {
		return store.Storage.PutIfMatch(ctx, key, data, version)
	})
}

type rootCreateCleanupFailureStore struct {
	storage.Storage
	publicationErr error
	cleanupErr     error
	mu             sync.Mutex
	publication    bool
}

func (store *rootCreateCleanupFailureStore) CreateIfAbsent(
	ctx context.Context, key string, data []byte,
) (storage.Version, error) {
	store.mu.Lock()
	if key == reservationsKey("root") && !store.publication {
		store.publication = true
		store.mu.Unlock()

		return "", store.publicationErr
	}

	store.mu.Unlock()

	return store.Storage.CreateIfAbsent(ctx, key, data)
}

func (store *rootCreateCleanupFailureStore) PutIfMatch(
	ctx context.Context, key string, data []byte, version storage.Version,
) (storage.Version, error) {
	store.mu.Lock()
	publication := store.publication
	store.mu.Unlock()

	if key == rootPoolRegistryKey && publication {
		return "", store.cleanupErr
	}

	return store.Storage.PutIfMatch(ctx, key, data, version)
}
