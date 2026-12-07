// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/appvia/ipam/internal/document"
	"github.com/appvia/ipam/storage"
	"github.com/appvia/ipam/storage/memory"
)

func TestCodecMigratedPairPreservesPoolAC14(t *testing.T) {
	t.Parallel()

	incarnation := "0123456789abcdef0123456789abcdef"
	allocationID := "018f22e2-1865-7be8-9f45-35d90607d0f7"
	pool := poolDocument{
		Pool: Pool{
			ID:     "prod-main",
			Family: 4,
			Parent: &ParentRef{
				PoolID:       "global",
				AllocationID: "pool:prod-main:" + incarnation,
			},
			Description: "production",
			Labels:      map[string]string{"team": "platform"},
			Policy:      PoolPolicy{Strategy: StrategyBestFit},
			Ranges: []NamedRange{
				{Name: "primary", Request: RangeRequest{CIDR: netip.MustParsePrefix("10.0.0.0/16")}},
			},
			CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/16")},
		},
		Incarnation:   incarnation,
		SchemaVersion: document.SchemaVersionV3,
		MigrationCIDRs: []netip.Prefix{
			netip.MustParsePrefix("10.0.0.0/16"),
		},
	}
	state := reservationsDocument{
		PoolID:        pool.ID,
		Incarnation:   incarnation,
		SchemaVersion: document.SchemaVersionV4,
		Ranges:        append([]NamedRange(nil), pool.Ranges...),
		RangeRevision: "fedcba9876543210fedcba9876543210",
		Allocations: map[string]Allocation{
			allocationID: {
				ID:     allocationID,
				PoolID: pool.ID,
				Request: Request{
					Kind:         RequestNext,
					PrefixLength: 24,
				},
				CIDR:        netip.MustParsePrefix("10.0.0.0/24"),
				Description: "application",
				Labels:      map[string]string{"owner": "platform"},
				CreatedAt:   time.Date(2026, time.October, 30, 12, 0, 0, 0, time.UTC),
			},
		},
		Cooldown: Cooldown{Mode: CooldownStrict, Duration: time.Hour},
		Released: map[netip.Prefix]time.Time{
			netip.MustParsePrefix("10.0.1.0/24"): time.Date(2026, time.October, 30, 13, 0, 0, 0, time.UTC),
		},
	}

	poolData, err := encodePoolDocument(pool)
	if err != nil {
		t.Fatalf("encodePoolDocument() unexpected error: %v", err)
	}

	stateData, err := encodeAllocationStateDocument(state, true)
	if err != nil {
		t.Fatalf("encodeAllocationStateDocument() unexpected error: %v", err)
	}

	decodedPool, err := decodePoolDocument(poolData, pool.ID)
	if err != nil {
		t.Fatalf("decodePoolDocument() unexpected error: %v", err)
	}

	decodedState, err := decodeAllocationsDocument(stateData, pool.ID)
	if err != nil {
		t.Fatalf("decodeAllocationsDocument() unexpected error: %v", err)
	}

	assembled, err := assembleMigratedPool(decodedPool, decodedState)
	if err != nil {
		t.Fatalf("assembleMigratedPool() unexpected error: %v", err)
	}

	if !reflect.DeepEqual(assembled.Pool, pool.Pool) {
		t.Fatalf("assembled pool = %#v, want %#v", assembled.Pool, pool.Pool)
	}

	if !reflect.DeepEqual(decodedState, state) {
		t.Fatalf("decoded state = %#v, want %#v", decodedState, state)
	}

	base := memory.New()
	if _, err := base.CreateIfAbsent(t.Context(), poolKey(pool.ID), poolData); err != nil {
		t.Fatalf("store migrated pool: %v", err)
	}

	if _, err := base.CreateIfAbsent(t.Context(), allocationsKey(pool.ID), stateData); err != nil {
		t.Fatalf("store migrated allocation state: %v", err)
	}

	recording := &migrationRecordingStore{Storage: base}
	client := New(recording, WithClock(func() time.Time {
		return time.Date(2026, time.October, 30, 12, 0, 0, 0, time.UTC)
	}))

	readPool, err := client.GetPool(t.Context(), pool.ID)
	if err != nil {
		t.Fatalf("GetPool() migrated pair: %v", err)
	}

	wantPool := clonePool(pool.Pool)

	wantPool.Policy.Cooldown = state.Cooldown
	if !reflect.DeepEqual(readPool, wantPool) {
		t.Fatalf("GetPool() = %#v, want %#v", readPool, wantPool)
	}

	readAllocations, err := client.ListAllocations(t.Context(), pool.ID)
	if err != nil {
		t.Fatalf("ListAllocations() migrated pair: %v", err)
	}

	if len(readAllocations) != 1 || !reflect.DeepEqual(readAllocations[0], state.Allocations[allocationID]) {
		t.Fatalf("ListAllocations() = %#v, want original allocation", readAllocations)
	}

	if len(recording.writes) != 0 {
		t.Fatalf("migrated reads wrote %v", recording.writes)
	}

	newID := "018f22e2-1865-7be8-9f45-35d90607d0f8"
	if _, err := client.Allocate(t.Context(), pool.ID, AllocationSpec{
		ID:   newID,
		CIDR: netip.MustParsePrefix("10.0.2.0/24"),
	}); err != nil {
		t.Fatalf("Allocate() migrated pair: %v", err)
	}

	if !slices.Equal(recording.writes, []string{"put allocations/prod-main.json"}) {
		t.Fatalf("migrated allocation writes = %v, want one v4 state CAS", recording.writes)
	}

	updatedData, _, err := base.Get(t.Context(), allocationsKey(pool.ID))
	if err != nil {
		t.Fatalf("read updated migrated state: %v", err)
	}

	updated, err := decodeAllocationsDocument(updatedData, pool.ID)
	if err != nil {
		t.Fatalf("decode updated migrated state: %v", err)
	}

	if updated.RangeRevision != state.RangeRevision || !reflect.DeepEqual(updated.Ranges, state.Ranges) ||
		!reflect.DeepEqual(updated.Allocations[allocationID], state.Allocations[allocationID]) {
		t.Fatalf("v4 allocation write changed range or original allocation state: %#v", updated)
	}
}

func TestCodecMigratedPairRejectsUnresolvedOrMismatchedAC14(t *testing.T) {
	t.Parallel()

	incarnation := "0123456789abcdef0123456789abcdef"
	pool := poolDocument{
		Pool:           Pool{ID: "prod-main", Family: 4, Policy: PoolPolicy{Strategy: StrategyLowest}},
		Incarnation:    incarnation,
		SchemaVersion:  document.SchemaVersionV3,
		MigrationCIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/16")},
	}
	ranges := []NamedRange{{
		Name: "primary", Request: RangeRequest{CIDR: netip.MustParsePrefix("10.0.0.0/16")},
	}}

	tests := []struct {
		name  string
		state reservationsDocument
	}{
		{
			name: "pre-v4 state is unresolved",
			state: reservationsDocument{
				PoolID: pool.ID, Incarnation: incarnation,
				SchemaVersion: document.SchemaVersionV3,
				Allocations:   map[string]Allocation{},
			},
		},
		{
			name: "incarnation mismatch",
			state: reservationsDocument{
				PoolID: pool.ID, Incarnation: "fedcba9876543210fedcba9876543210",
				SchemaVersion: document.SchemaVersionV4,
				Ranges:        ranges, RangeRevision: incarnation,
				Allocations: map[string]Allocation{},
			},
		},
		{
			name: "pool id mismatch",
			state: reservationsDocument{
				PoolID: "other", Incarnation: incarnation,
				SchemaVersion: document.SchemaVersionV4,
				Ranges:        ranges, RangeRevision: incarnation,
				Allocations: map[string]Allocation{},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := assembleMigratedPool(pool, test.state)
			if err == nil || (!errors.Is(err, ErrConflict) && !errors.Is(err, ErrInvalidArgument)) {
				t.Fatalf("assembleMigratedPool() error = %v, want conflict or invalid argument", err)
			}
		})
	}
}

func TestCodecMigratedStateRewritesEmptyReleasedMapAC14(t *testing.T) {
	t.Parallel()

	state := reservationsDocument{
		PoolID:        "prod-main",
		Incarnation:   "0123456789abcdef0123456789abcdef",
		SchemaVersion: document.SchemaVersionV4,
		Ranges: []NamedRange{{
			Name: "primary", Request: RangeRequest{CIDR: netip.MustParsePrefix("10.0.0.0/16")},
		}},
		RangeRevision: "fedcba9876543210fedcba9876543210",
		Allocations:   map[string]Allocation{},
	}

	data, err := encodeAllocationStateDocument(state, true)
	if err != nil {
		t.Fatalf("initial encodeAllocationStateDocument() error: %v", err)
	}

	decoded, err := decodeAllocationsDocument(data, state.PoolID)
	if err != nil {
		t.Fatalf("decodeAllocationsDocument() error: %v", err)
	}

	if _, err := encodeAllocationStateDocument(decoded, true); err != nil {
		t.Fatalf("v4 rewrite with empty released object: %v", err)
	}
}

func TestCodecMalformedV3IsInvalidRatherThanFutureAC43(t *testing.T) {
	t.Parallel()

	_, err := decodePoolDocument([]byte(
		`{"schema_version":3,"kind":"pool","pool_id":"prod-main"}`,
	), "prod-main")
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("decodePoolDocument() error = %v, want invalid argument", err)
	}
}

func TestLegacyReadAndAllocationExposeNamesWithoutMigrationAC30(t *testing.T) {
	t.Parallel()

	base := memory.New()
	creator := New(base, WithClock(func() time.Time {
		return time.Date(2026, time.October, 30, 12, 0, 0, 0, time.UTC)
	}), WithIDGenerator(func() string {
		return "018f22e2-1865-7be8-9f45-35d90607d0f7"
	}))

	created, err := creator.CreatePool(t.Context(), PoolSpec{
		ID:     "prod-main",
		CIDRs:  []netip.Prefix{netip.MustParsePrefix("10.0.0.0/16")},
		Policy: PoolPolicy{Strategy: StrategyLowest},
	})
	if err != nil {
		t.Fatalf("CreatePool() setup: %v", err)
	}

	if len(created.Ranges) != 1 || created.Ranges[0].Name != "cidr-v4-0a000000-10" {
		t.Fatalf("created ranges = %#v, want deterministic synthetic name", created.Ranges)
	}

	recording := &migrationRecordingStore{Storage: base}
	client := New(recording, WithClock(creator.clock), WithIDGenerator(creator.idGenerator))

	pool, state, _, _, _, err := client.readPoolStateWithKey(t.Context(), "allocate", created.ID)
	if err != nil {
		t.Fatalf("readPoolStateWithKey() unexpected error: %v", err)
	}

	if !reflect.DeepEqual(pool.Ranges, created.Ranges) || state.SchemaVersion != document.SchemaVersionV1 {
		t.Fatalf("legacy read pool ranges/state version = %#v/%d, want %#v/1",
			pool.Ranges, state.SchemaVersion, created.Ranges)
	}

	if len(recording.writes) != 0 {
		t.Fatalf("read performed migration writes: %v", recording.writes)
	}

	if _, err := client.Allocate(t.Context(), created.ID, AllocationSpec{PrefixLength: 24}); err != nil {
		t.Fatalf("Allocate() unexpected error: %v", err)
	}

	if !slices.Equal(recording.writes, []string{"put reservations/prod-main.json"}) {
		t.Fatalf("allocation writes = %v, want only the legacy-state CAS", recording.writes)
	}

	stateData, _, err := base.Get(t.Context(), reservationsKey(created.ID))
	if err != nil {
		t.Fatalf("read legacy state: %v", err)
	}

	var header struct {
		SchemaVersion int `json:"schema_version"`
	}
	if err := json.Unmarshal(stateData, &header); err != nil {
		t.Fatalf("decode legacy state header: %v", err)
	}

	if header.SchemaVersion != document.SchemaVersionV1 {
		t.Fatalf("allocation changed legacy schema to %d", header.SchemaVersion)
	}

	_, _, err = base.Get(t.Context(), allocationsKey(created.ID))
	if !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("allocation migration key error = %v, want not found", err)
	}
}

type migrationRecordingStore struct {
	storage.Storage
	writes []string
}

func (store *migrationRecordingStore) CreateIfAbsent(
	ctx context.Context, key string, data []byte,
) (storage.Version, error) {
	store.writes = append(store.writes, "create "+key)

	return store.Storage.CreateIfAbsent(ctx, key, data)
}

func (store *migrationRecordingStore) PutIfMatch(
	ctx context.Context, key string, data []byte, version storage.Version,
) (storage.Version, error) {
	store.writes = append(store.writes, "put "+key)

	return store.Storage.PutIfMatch(ctx, key, data, version)
}

func (store *migrationRecordingStore) DeleteIfMatch(
	ctx context.Context, key string, version storage.Version,
) error {
	store.writes = append(store.writes, "delete "+key)

	return store.Storage.DeleteIfMatch(ctx, key, version)
}
