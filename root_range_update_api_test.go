// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"bytes"
	"net/netip"
	"reflect"
	"slices"
	"testing"

	"github.com/appvia/ipam/storage/memory"
)

func TestUpdatePoolRangesInUseAndAtomicity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		family  int
		update  func([]NamedRange) []NamedRange
		wantCID []string
	}{
		{
			name: "AC-1 AC-10 AC-20 AC-50 substitutes a contained range within the final set",
			update: func(current []NamedRange) []NamedRange {
				return append(
					withoutRangeCIDR(current, "192.0.2.0/24"),
					namedRange("addition", "192.0.2.128/25"),
				)
			},
			wantCID: []string{"10.0.0.0/16", "192.0.2.128/25"},
		},
		{
			name:   "AC-1 AC-2 adds IPv6 range in place",
			family: 6,
			update: func(current []NamedRange) []NamedRange {
				return append(current, namedRange("addition", "2001:db8:3::/48"))
			},
			wantCID: []string{"2001:db8:1::/48", "2001:db8:2::/48", "2001:db8:3::/48"},
		},
		{
			name: "AC-14 AC-21 changes unused CIDR in place",
			update: func(current []NamedRange) []NamedRange {
				return replaceRangeCIDR(current, "192.0.2.0/24", namedRange("secondary", "203.0.113.0/24"))
			},
			wantCID: []string{"10.0.0.0/16", "203.0.113.0/24"},
		},
		{
			name: "AC-35 renames used range in place",
			update: func(current []NamedRange) []NamedRange {
				updated := slices.Clone(current)
				for index := range updated {
					if updated[index].Request.CIDR == netip.MustParsePrefix("10.0.0.0/16") {
						updated[index].Name = "main"
					}
				}

				return updated
			},
			wantCID: []string{"10.0.0.0/16", "192.0.2.0/24"},
		},
		{
			name: "AC-38 widens used range in place",
			update: func(current []NamedRange) []NamedRange {
				return replaceRangeCIDR(current, "10.0.0.0/16", namedRange("primary", "10.0.0.0/8"))
			},
			wantCID: []string{"10.0.0.0/8", "192.0.2.0/24"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			family := test.family
			if family == 0 {
				family = 4
			}

			fixture := newRootRangeUpdateFixture(t, family)
			beforePool := storedBytes(t, fixture.store, poolKey(fixture.root.ID))
			beforeState := readRootRangeState(t, fixture.store, fixture.root.ID)
			beforeRootAllocations, err := fixture.client.ListAllocations(t.Context(), fixture.root.ID)
			assertNoError(t, err)
			beforeChild, err := fixture.client.GetPool(t.Context(), fixture.child.ID)
			assertNoError(t, err)

			desired := test.update(fixture.root.Ranges)
			updated, err := fixture.client.UpdatePoolRanges(t.Context(), fixture.root.ID, desired)
			assertNoError(t, err)

			wantCIDRs := testPrefixes(test.wantCID...)
			if !slices.Equal(updated.CIDRs, wantCIDRs) {
				t.Fatalf("updated CIDRs = %v, want %v", updated.CIDRs, wantCIDRs)
			}

			if !bytes.Equal(storedBytes(t, fixture.store, poolKey(fixture.root.ID)), beforePool) {
				t.Fatal("range update changed the pool document")
			}

			afterState := readRootRangeState(t, fixture.store, fixture.root.ID)
			beforeState.Ranges = afterState.Ranges

			beforeState.RangeRevision = afterState.RangeRevision
			if !reflect.DeepEqual(afterState, beforeState) {
				t.Fatalf("range update changed unrelated state: before %#v after %#v", beforeState, afterState)
			}

			afterRootAllocations, err := fixture.client.ListAllocations(t.Context(), fixture.root.ID)
			assertNoError(t, err)

			if !reflect.DeepEqual(afterRootAllocations, beforeRootAllocations) {
				t.Fatalf("root allocations changed: before %#v after %#v", beforeRootAllocations, afterRootAllocations)
			}

			afterChild, err := fixture.client.GetPool(t.Context(), fixture.child.ID)
			assertNoError(t, err)

			if !reflect.DeepEqual(afterChild, beforeChild) {
				t.Fatalf("child changed: before %#v after %#v", beforeChild, afterChild)
			}
		})
	}
}

func TestUpdatePoolRangesRejectsStaleMutatorSource(t *testing.T) {
	t.Parallel()

	fixture := newRootRangeUpdateFixture(t, 4)
	source := slices.Clone(fixture.root.Ranges)
	first := append(slices.Clone(source), namedRange("first", "203.0.113.0/24"))

	updated, err := fixture.client.UpdatePoolRanges(t.Context(), fixture.root.ID, first)
	assertNoError(t, err)

	stale := append(slices.Clone(source), namedRange("stale", "198.51.100.0/24"))

	_, err = fixture.client.UpdatePoolRanges(t.Context(), fixture.root.ID, stale, source)
	if !conflictReason(err, "range_update_conflict") {
		t.Fatalf("stale update error = %v, want range_update_conflict", err)
	}

	stored := readRootRangeState(t, fixture.store, fixture.root.ID)
	if !slices.Equal(stored.Ranges, updated.Ranges) {
		t.Fatalf("stale update changed ranges: got %v want %v", stored.Ranges, updated.Ranges)
	}
}

func TestUpdatePoolRangesEquivalentSetWritesNothingAC15AC49(t *testing.T) {
	t.Parallel()

	fixture := newRootRangeUpdateFixture(t, 4)
	desired := slices.Clone(fixture.root.Ranges)
	slices.Reverse(desired)
	desired[0].Request.CIDR = netip.MustParsePrefix("192.0.2.9/24")
	before := rangeMigrationSnapshot(t, fixture.store)
	recording := &migrationRecordingStore{Storage: fixture.store}

	updated, err := New(recording, WithSleeper(noSleep)).UpdatePoolRanges(t.Context(), fixture.root.ID, desired)
	assertNoError(t, err)

	if !reflect.DeepEqual(updated, fixture.root) {
		t.Fatalf("equivalent update = %#v, want %#v", updated, fixture.root)
	}

	if len(recording.writes) != 0 {
		t.Fatalf("equivalent update writes = %v", recording.writes)
	}

	if !reflect.DeepEqual(rangeMigrationSnapshot(t, fixture.store), before) {
		t.Fatal("equivalent update changed stored state")
	}
}

func TestUpdatePoolRangesRejectsInvalidFinalSetWithoutMutation(t *testing.T) {
	t.Parallel()

	fixture := newRootRangeUpdateFixture(t, 4)
	tests := []struct {
		name       string
		desired    []NamedRange
		wantReason string
	}{
		{
			name:       "AC-11 AC-12 AC-22 removes allocation and child-carve range",
			desired:    withoutRangeCIDR(fixture.root.Ranges, "10.0.0.0/16"),
			wantReason: RangeReasonInUse,
		},
		{
			name: "AC-13 mixed final proposal invalidates existing use",
			desired: append(withoutRangeCIDR(fixture.root.Ranges, "10.0.0.0/16"),
				namedRange("replacement", "198.51.100.0/24")),
			wantReason: RangeReasonInUse,
		},
		{
			name: "AC-51 alternative range does not contain existing use",
			desired: replaceRangeCIDR(
				fixture.root.Ranges, "10.0.0.0/16", namedRange("primary", "10.0.0.0/24"),
			),
			wantReason: RangeReasonInUse,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			before := rangeMigrationSnapshot(t, fixture.store)
			recording := &migrationRecordingStore{Storage: fixture.store}

			_, err := New(recording, WithSleeper(noSleep)).UpdatePoolRanges(t.Context(), fixture.root.ID, test.desired)
			assertRangeError(t, err, ErrConflict, test.wantReason)

			if len(recording.writes) != 0 {
				t.Fatalf("rejected update writes = %v", recording.writes)
			}

			if !reflect.DeepEqual(rangeMigrationSnapshot(t, fixture.store), before) {
				t.Fatal("rejected update changed stored state")
			}
		})
	}
}

func TestUpdatePoolRangesRejectsChildAndPreMigrationWithoutMutation(t *testing.T) {
	t.Parallel()

	t.Run("AC-24 AC-26 migrated child", func(t *testing.T) {
		fixture := newRootRangeUpdateFixture(t, 4)
		before := rangeMigrationSnapshot(t, fixture.store)
		recording := &migrationRecordingStore{Storage: fixture.store}

		_, err := New(recording, WithSleeper(noSleep)).UpdatePoolRanges(t.Context(), fixture.child.ID, fixture.child.Ranges)
		assertRangeError(t, err, ErrConflict, RangeReasonUnsupportedChildUpdate)

		if len(recording.writes) != 0 {
			t.Fatalf("child update writes = %v", recording.writes)
		}

		if !reflect.DeepEqual(rangeMigrationSnapshot(t, fixture.store), before) {
			t.Fatal("child update changed stored state")
		}
	})

	t.Run("pre-migration root", func(t *testing.T) {
		store := memory.New()
		client := newTestClient(store)
		root := mustCreatePool(t, client, "legacy-root", "10.0.0.0/24")
		before := rangeMigrationSnapshot(t, store)
		recording := &migrationRecordingStore{Storage: store}

		_, err := New(recording, WithSleeper(noSleep)).UpdatePoolRanges(t.Context(), root.ID, root.Ranges)
		if !conflictReason(err, "range_migration_required") {
			t.Fatalf("pre-migration update error = %v", err)
		}

		if len(recording.writes) != 0 {
			t.Fatalf("pre-migration update writes = %v", recording.writes)
		}

		if !reflect.DeepEqual(rangeMigrationSnapshot(t, store), before) {
			t.Fatal("pre-migration update changed stored state")
		}
	})
}
