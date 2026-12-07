// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"net/netip"
	"testing"
)

func TestDiffNamedRangesUsesCompleteFinalSet(t *testing.T) {
	t.Parallel()

	explicit := func(name, cidr string) NamedRange {
		return NamedRange{Name: name, Request: RangeRequest{CIDR: netip.MustParsePrefix(cidr)}}
	}

	tests := []struct {
		name    string
		current []NamedRange
		desired []NamedRange
		verify  func(*testing.T, namedRangeDiff)
	}{
		{
			name:    "AC-49 equivalent spelling and order have no semantic diff",
			current: []NamedRange{explicit("secondary", "198.51.100.0/24"), explicit("primary", "192.0.2.0/24")},
			desired: []NamedRange{explicit("primary", "192.0.2.42/24"), explicit("secondary", "198.51.100.9/24")},
			verify: func(t *testing.T, diff namedRangeDiff) {
				t.Helper()

				if !diff.empty() {
					t.Fatalf("diffNamedRanges() = %+v, want no change", diff)
				}
			},
		},
		{
			name:    "AC-50 add contained ranges while removing the wider range",
			current: []NamedRange{explicit("legacy", "192.0.2.0/24")},
			desired: []NamedRange{explicit("right", "192.0.2.128/25"), explicit("left", "192.0.2.0/25")},
			verify: func(t *testing.T, diff namedRangeDiff) {
				t.Helper()

				if len(diff.Added) != 2 || len(diff.Removed) != 1 || len(diff.Changed) != 0 || len(diff.Renamed) != 0 {
					t.Fatalf("diffNamedRanges() = %+v, want two additions and one removal", diff)
				}
			},
		},
		{
			name:    "AC-35 same CIDR under another name is a rename",
			current: []NamedRange{explicit("old", "192.0.2.0/24")},
			desired: []NamedRange{explicit("new", "192.0.2.0/24")},
			verify: func(t *testing.T, diff namedRangeDiff) {
				t.Helper()

				if len(diff.Renamed) != 1 || len(diff.Added) != 0 || len(diff.Removed) != 0 {
					t.Fatalf("diffNamedRanges() = %+v, want one rename", diff)
				}
			},
		},
		{
			name:    "same name with another CIDR is a CIDR change",
			current: []NamedRange{explicit("primary", "192.0.2.0/24")},
			desired: []NamedRange{explicit("primary", "198.51.100.0/24")},
			verify: func(t *testing.T, diff namedRangeDiff) {
				t.Helper()

				if len(diff.Changed) != 1 {
					t.Fatalf("diffNamedRanges() = %+v, want one CIDR change", diff)
				}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			diff, err := diffNamedRanges(test.current, test.desired, 4)
			if err != nil {
				t.Fatalf("diffNamedRanges() unexpected error: %v", err)
			}

			test.verify(t, diff)
		})
	}
}

func TestDiffNamedRangesRejectsInvalidFinalSet(t *testing.T) {
	t.Parallel()

	current := []NamedRange{{
		Name: "legacy", Request: RangeRequest{CIDR: netip.MustParsePrefix("192.0.2.0/24")},
	}}
	desired := []NamedRange{
		{Name: "left", Request: RangeRequest{CIDR: netip.MustParsePrefix("192.0.2.0/25")}},
		{Name: "overlap", Request: RangeRequest{CIDR: netip.MustParsePrefix("192.0.2.64/26")}},
	}

	_, err := diffNamedRanges(current, desired, 4)
	assertRangeError(t, err, ErrInvalidCIDR, "overlap")
}
