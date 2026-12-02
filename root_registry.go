// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"errors"
	"fmt"

	"github.com/appvia/ipam/storage"
)

type rootRegistryTransition struct {
	Seed  func(context.Context) (rootPoolRegistry, error)
	Apply func(*rootPoolRegistry) (bool, error)
}

func (client *Client) transitionRootPoolRegistry(
	ctx context.Context,
	transition rootRegistryTransition,
) (rootPoolRegistry, error) {
	if transition.Apply == nil {
		return rootPoolRegistry{}, fmt.Errorf("root registry transition apply: %w", ErrInvalidArgument)
	}

	var last error

	for attempt := 1; ; attempt++ {
		registry, version, exists, err := client.readRootPoolRegistry(ctx, transition.Seed)
		if err != nil {
			return rootPoolRegistry{}, err
		}

		changed, err := transition.Apply(&registry)
		if err != nil {
			return rootPoolRegistry{}, err
		}

		if !changed && exists {
			return registry, nil
		}

		registry, err = canonicalRootPoolRegistry(registry)
		if err != nil {
			return rootPoolRegistry{}, err
		}

		data, err := encodeRootPoolRegistry(registry)
		if err != nil {
			return rootPoolRegistry{}, err
		}

		if exists {
			_, err = client.store.PutIfMatch(ctx, rootPoolRegistryKey, data, version)
		} else {
			_, err = client.store.CreateIfAbsent(ctx, rootPoolRegistryKey, data)
		}

		if err == nil {
			return registry, nil
		}

		if errors.Is(err, storage.ErrUnknownOutcome) {
			observed, _, getErr := client.store.Get(ctx, rootPoolRegistryKey)
			if getErr == nil {
				decoded, decodeErr := decodeRootPoolRegistry(observed)
				if decodeErr != nil {
					return rootPoolRegistry{}, decodeErr
				}

				if rootPoolRegistriesEqual(decoded, registry) {
					return decoded, nil
				}
			} else if !errors.Is(getErr, storage.ErrNotFound) {
				return rootPoolRegistry{}, errors.Join(err, getErr)
			}
		} else if !errors.Is(err, storage.ErrPreconditionFailed) {
			return rootPoolRegistry{}, err
		}

		last = err

		if client.attemptsExhausted(attempt) {
			return rootPoolRegistry{}, contentionError("update root registry", "", "", last)
		}

		if waitErr := client.waitRetryAfter(ctx, attempt-1, last); waitErr != nil {
			return rootPoolRegistry{}, waitErr
		}
	}
}

func (client *Client) readRootPoolRegistry(
	ctx context.Context,
	seed func(context.Context) (rootPoolRegistry, error),
) (rootPoolRegistry, storage.Version, bool, error) {
	data, version, err := client.store.Get(ctx, rootPoolRegistryKey)
	if err == nil {
		registry, decodeErr := decodeRootPoolRegistry(data)

		return registry, version, true, decodeErr
	}

	if !errors.Is(err, storage.ErrNotFound) {
		return rootPoolRegistry{}, "", false, err
	}

	if seed == nil {
		return rootPoolRegistry{}, "", false, fmt.Errorf("root registry seed is required: %w", ErrInvalidArgument)
	}

	registry, err := seed(ctx)
	if err != nil {
		return rootPoolRegistry{}, "", false, err
	}

	canonical, err := canonicalRootPoolRegistry(registry)
	if err != nil {
		return rootPoolRegistry{}, "", false, err
	}

	return canonical, "", false, nil
}
