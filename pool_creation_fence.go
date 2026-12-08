// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/appvia/ipam/storage"
)

const poolCreateFencesPrefix = "pool-creates/"

func poolCreateFenceKey(poolID, incarnation string) string {
	return poolCreateFencesPrefix + poolID + "/" + incarnation + documentSuffix
}

// RecoverPoolCreate clears durable create fences after callers have quiesced
// every creator for poolID. It is an operator recovery action, not a part of
// normal pool deletion.
func (client *Client) RecoverPoolCreate(ctx context.Context, poolID string) error {
	if err := validateClient(client); err != nil {
		return err
	}

	if err := validatePoolID(poolID); err != nil {
		return &OpError{Op: "recover pool create", Pool: poolID, Err: err}
	}

	removed, err := client.removePoolCreateFences(ctx, poolID)
	if err != nil {
		return err
	}

	if !removed {
		return &OpError{Op: "recover pool create", Pool: poolID, Err: ErrNotFound}
	}

	return nil
}

func (client *Client) removePoolCreateFences(ctx context.Context, poolID string) (bool, error) {
	keys, err := client.store.List(ctx, poolCreateFencesPrefix+poolID+"/")
	if err != nil {
		return false, err
	}

	removed := false

	for _, key := range keys {
		incarnation := strings.TrimSuffix(
			strings.TrimPrefix(key, poolCreateFencesPrefix+poolID+"/"), documentSuffix,
		)
		if !validIncarnation(incarnation) {
			return false, fmt.Errorf("invalid pool create fence key %q: %w", key, ErrInvalidArgument)
		}

		data, version, getErr := client.store.Get(ctx, key)
		if errors.Is(getErr, storage.ErrNotFound) {
			continue
		}

		if getErr != nil {
			return removed, getErr
		}

		if !bytes.Equal(data, []byte(incarnation)) {
			return false, fmt.Errorf("pool create fence %q is invalid: %w", key, ErrConflict)
		}

		if err := client.releasePoolCreateFence(ctx, poolID, incarnation, version); err != nil {
			return removed, err
		}

		removed = true
	}

	return removed, nil
}

func (client *Client) acquirePoolCreateFence(
	ctx context.Context,
	poolID, incarnation string,
) (storage.Version, error) {
	key := poolCreateFenceKey(poolID, incarnation)
	data := []byte(incarnation)

	version, err := client.store.CreateIfAbsent(ctx, key, data)
	if err == nil {
		return version, nil
	}

	if !errors.Is(err, storage.ErrUnknownOutcome) {
		return "", fmt.Errorf("create pool fence: %w", err)
	}

	observed, observedVersion, getErr := client.store.Get(ctx, key)
	if getErr != nil {
		return "", errors.Join(err, getErr)
	}

	if !bytes.Equal(observed, data) {
		return "", fmt.Errorf("create pool fence contains different incarnation: %w", ErrConflict)
	}

	return observedVersion, nil
}

func (client *Client) releasePoolCreateFence(
	ctx context.Context,
	poolID, incarnation string,
	version storage.Version,
) error {
	key := poolCreateFenceKey(poolID, incarnation)

	for attempt := 1; ; attempt++ {
		err := client.store.DeleteIfMatch(ctx, key, version)
		if err == nil || errors.Is(err, storage.ErrNotFound) {
			return nil
		}

		if !errors.Is(err, storage.ErrUnknownOutcome) && !errors.Is(err, storage.ErrPreconditionFailed) {
			return err
		}

		observed, current, getErr := client.store.Get(ctx, key)
		if errors.Is(getErr, storage.ErrNotFound) {
			return nil
		}

		if getErr != nil {
			return errors.Join(err, getErr)
		}

		if !bytes.Equal(observed, []byte(incarnation)) {
			return fmt.Errorf("create pool fence changed before cleanup: %w", ErrConflict)
		}

		version = current

		if client.attemptsExhausted(attempt) {
			return contentionError("release pool create fence", poolID, "", err)
		}

		if waitErr := client.waitRetryAfter(ctx, attempt-1, err); waitErr != nil {
			return waitErr
		}
	}
}
