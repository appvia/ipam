// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/appvia/ipam"
	"github.com/appvia/ipam/internal/document"
	"github.com/appvia/ipam/storage"
	"github.com/appvia/ipam/storage/memory"
)

func TestOlderClientRejectsMigratedDocumentsBeforeWritesAC43AC45(t *testing.T) {
	operations := []struct {
		name string
		run  func(context.Context, *ipam.Client) error
	}{
		{
			name: "read",
			run: func(ctx context.Context, client *ipam.Client) error {
				_, err := client.GetPool(ctx, "prod-main")

				return err
			},
		},
		{
			name: "allocate",
			run: func(ctx context.Context, client *ipam.Client) error {
				_, err := client.Allocate(ctx, "prod-main", ipam.AllocationSpec{
					ID:           "018f22e2-1865-7be8-9f45-35d90607d0f8",
					PrefixLength: 24,
				})

				return err
			},
		},
		{
			name: "metadata update",
			run: func(ctx context.Context, client *ipam.Client) error {
				return client.UpdatePoolMetadata(ctx, "prod-main", "changed", map[string]string{})
			},
		},
		{
			name: "policy update",
			run: func(ctx context.Context, client *ipam.Client) error {
				return client.UpdatePoolPolicy(ctx, "prod-main", ipam.PoolPolicy{
					Strategy: ipam.StrategyLowest,
				})
			},
		},
	}

	fixtures := []struct {
		name string
		file string
	}{
		{name: "v3 pool with v4 state", file: "pool_v3.json"},
		{name: "v4 state after legacy pool decode", file: "pool_v2.json"},
	}

	for _, fixture := range fixtures {
		for _, operation := range operations {
			t.Run(fixture.name+"/"+operation.name, func(t *testing.T) {
				base := seedNamedRangeStore(t, fixture.file)
				recorder := &recordingStore{Storage: base}
				store := &olderCodecRecordingStore{recordingStore: recorder}

				err := operation.run(t.Context(), ipam.New(store))
				if !errors.Is(err, ipam.ErrUnsupportedSchema) {
					t.Fatalf("operation error = %v, want ErrUnsupportedSchema", err)
				}

				if len(recorder.writes) != 0 {
					t.Fatalf("operation writes = %v, want none", recorder.writes)
				}
			})
		}
	}
}

func TestOlderCLIRejectsMigratedReadAndUpdateAC44AC45(t *testing.T) {
	commands := []struct {
		name string
		args []string
	}{
		{name: "read", args: []string{"pool", "get", "prod-main"}},
		{name: "update", args: []string{"pool", "update", "prod-main", "--description", "changed"}},
		{name: "range update", args: []string{"pool", "update", "prod-main", "--add-range", "new=10.2.0.0/24"}},
	}

	fixtures := []string{"pool_v3.json", "pool_v2.json"}

	for _, fixture := range fixtures {
		for _, command := range commands {
			t.Run(fixture+"/"+command.name, func(t *testing.T) {
				base := seedNamedRangeStore(t, fixture)
				recorder := &recordingStore{Storage: base}
				store := &olderCodecRecordingStore{recordingStore: recorder}

				var stdout, stderr bytes.Buffer

				code := runCLI(t.Context(), command.args, &stdout, &stderr,
					func(key string) string {
						if key == "IPAM_BACKEND" {
							return "mem://"
						}

						return ""
					},
					func(context.Context, string) (*ipam.Client, error) { return ipam.New(store), nil },
					func(context.Context, string) (storage.Storage, error) { return store, nil },
				)

				if code != exitError {
					t.Fatalf("exit code = %d, want %d; stderr %q", code, exitError, stderr.String())
				}

				if !strings.Contains(stderr.String(), "unsupported schema") {
					t.Fatalf("stderr = %q, want unsupported-schema category", stderr.String())
				}

				if len(recorder.writes) != 0 {
					t.Fatalf("CLI writes = %v, want none", recorder.writes)
				}
			})
		}
	}
}

// olderCodecRecordingStore models the pre-v3/v4 read boundary before the
// current client sees document bytes.
type olderCodecRecordingStore struct {
	*recordingStore
}

func (store *olderCodecRecordingStore) Get(
	ctx context.Context, key string,
) ([]byte, storage.Version, error) {
	data, version, err := store.recordingStore.Get(ctx, key)
	if err != nil {
		return nil, "", err
	}

	var decodeErr error

	switch {
	case strings.HasPrefix(key, "pools/"):
		id := strings.TrimSuffix(strings.TrimPrefix(key, "pools/"), ".json")
		_, decodeErr = document.DecodePool(data, id)
	case strings.HasPrefix(key, "reservations/"):
		id := strings.TrimSuffix(strings.TrimPrefix(key, "reservations/"), ".json")
		_, decodeErr = document.DecodeReservations(data, id)
	case strings.HasPrefix(key, "allocations/"):
		id := strings.TrimSuffix(strings.TrimPrefix(key, "allocations/"), ".json")
		_, decodeErr = document.DecodeAllocations(data, id)
	}

	if errors.Is(decodeErr, document.ErrUnsupportedSchema) {
		return nil, "", ipam.ErrUnsupportedSchema
	}

	if decodeErr != nil {
		return nil, "", decodeErr
	}

	return data, version, nil
}

func seedNamedRangeStore(t *testing.T, poolFixture string) storage.Storage {
	t.Helper()

	poolData, err := os.ReadFile(filepath.Join("..", "..", "internal", "document", "testdata", poolFixture))
	if err != nil {
		t.Fatalf("read migrated pool fixture: %v", err)
	}

	stateData, err := os.ReadFile(filepath.Join("..", "..", "internal", "document", "testdata", "allocations_v4.json"))
	if err != nil {
		t.Fatalf("read migrated allocation fixture: %v", err)
	}

	store := memory.New()
	if _, err := store.CreateIfAbsent(t.Context(), "pools/prod-main.json", poolData); err != nil {
		t.Fatalf("seed migrated pool fixture: %v", err)
	}

	if _, err := store.CreateIfAbsent(t.Context(), "allocations/prod-main.json", stateData); err != nil {
		t.Fatalf("seed migrated state fixture: %v", err)
	}

	return store
}
