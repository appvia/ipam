// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
)

func TestCanonicalNamedRangesValidationMatrix(t *testing.T) {
	t.Parallel()

	explicit := func(name, cidr string) NamedRange {
		return NamedRange{Name: name, Request: RangeRequest{CIDR: netip.MustParsePrefix(cidr)}}
	}

	tests := []struct {
		name       string
		family     int
		ranges     []NamedRange
		want       []string
		wantErr    error
		wantReason string
	}{
		{
			name:   "AC-3 canonical aliases are masked and sorted by name",
			family: 4,
			ranges: []NamedRange{
				explicit("z-secondary", "198.51.100.7/24"),
				explicit("a-primary", "192.0.2.9/24"),
			},
			want: []string{"a-primary=192.0.2.0/24", "z-secondary=198.51.100.0/24"},
		},
		{
			name:   "AC-3 mapped IPv4 aliases become ordinary IPv4",
			family: 4,
			ranges: []NamedRange{explicit("primary", "::ffff:192.0.2.42/120")},
			want:   []string{"primary=192.0.2.0/24"},
		},
		{
			name:    "AC-4 IPv4 pool rejects IPv6 addition",
			family:  4,
			ranges:  []NamedRange{explicit("primary", "2001:db8::/32")},
			wantErr: ErrInvalidCIDR, wantReason: "address_family_mismatch",
		},
		{
			name:    "AC-5 IPv6 pool rejects IPv4 addition",
			family:  6,
			ranges:  []NamedRange{explicit("primary", "192.0.2.0/24")},
			wantErr: ErrInvalidCIDR, wantReason: "address_family_mismatch",
		},
		{
			name:    "AC-6 equal CIDRs overlap",
			family:  4,
			ranges:  []NamedRange{explicit("primary", "192.0.2.0/24"), explicit("duplicate", "192.0.2.0/24")},
			wantErr: ErrInvalidCIDR, wantReason: "overlap",
		},
		{
			name:    "AC-7 containing CIDR overlap",
			family:  4,
			ranges:  []NamedRange{explicit("wide", "192.0.2.0/24"), explicit("narrow", "192.0.2.0/25")},
			wantErr: ErrInvalidCIDR, wantReason: "overlap",
		},
		{
			name:    "AC-7 contained CIDR overlap",
			family:  4,
			ranges:  []NamedRange{explicit("narrow", "192.0.2.0/25"), explicit("wide", "192.0.2.0/24")},
			wantErr: ErrInvalidCIDR, wantReason: "overlap",
		},
		{
			name:    "AC-7 partial IPv6 CIDR overlap",
			family:  6,
			ranges:  []NamedRange{explicit("left", "2001:db8::/47"), explicit("right", "2001:db8:1::/48")},
			wantErr: ErrInvalidCIDR, wantReason: "overlap",
		},
		{
			name:   "AC-48 adjacent ranges remain valid",
			family: 4,
			ranges: []NamedRange{explicit("right", "192.0.2.128/25"), explicit("left", "192.0.2.0/25")},
			want:   []string{"left=192.0.2.0/25", "right=192.0.2.128/25"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := canonicalNamedRanges(test.ranges, test.family)
			if test.wantErr != nil {
				assertRangeError(t, err, test.wantErr, test.wantReason)

				return
			}

			if err != nil {
				t.Fatalf("canonicalNamedRanges() unexpected error: %v", err)
			}

			formatted := make([]string, len(got))
			for index, named := range got {
				formatted[index] = named.Name + "=" + named.Request.CIDR.String()
			}

			if !slices.Equal(formatted, test.want) {
				t.Fatalf("canonicalNamedRanges() = %v, want %v", formatted, test.want)
			}
		})
	}
}

func TestCanonicalNamedRangesFailureCategories(t *testing.T) {
	t.Parallel()

	valid := NamedRange{
		Name:    "primary",
		Request: RangeRequest{CIDR: netip.MustParsePrefix("192.0.2.0/24")},
	}

	tests := []struct {
		name       string
		ranges     []NamedRange
		wantErr    error
		wantReason string
	}{
		{name: "AC-33 missing name", ranges: []NamedRange{{Request: valid.Request}}, wantErr: ErrInvalidArgument, wantReason: "invalid_range_name"},
		{name: "AC-33 name over length limit", ranges: []NamedRange{{Name: strings.Repeat("a", 64), Request: valid.Request}}, wantErr: ErrInvalidArgument, wantReason: "invalid_range_name"},
		{name: "AC-33 uppercase name", ranges: []NamedRange{{Name: "Primary", Request: valid.Request}}, wantErr: ErrInvalidArgument, wantReason: "invalid_range_name"},
		{name: "AC-33 invalid name grammar", ranges: []NamedRange{{Name: "primary_1", Request: valid.Request}}, wantErr: ErrInvalidArgument, wantReason: "invalid_range_name"},
		{name: "AC-33 duplicate names", ranges: []NamedRange{valid, valid}, wantErr: ErrInvalidArgument, wantReason: "invalid_range_name"},
		{name: "AC-46 prefix root request", ranges: []NamedRange{{Name: "primary", Request: RangeRequest{PrefixLength: 24}}}, wantErr: ErrInvalidArgument, wantReason: "invalid_range_request"},
		{name: "AC-46 negative prefix request", ranges: []NamedRange{{Name: "primary", Request: RangeRequest{PrefixLength: -1}}}, wantErr: ErrInvalidArgument, wantReason: "invalid_range_request"},
		{name: "AC-46 request has both union fields", ranges: []NamedRange{{Name: "primary", Request: RangeRequest{CIDR: valid.Request.CIDR, PrefixLength: 24}}}, wantErr: ErrInvalidArgument, wantReason: "invalid_range_request"},
		{name: "AC-46 request has no union field", ranges: []NamedRange{{Name: "primary"}}, wantErr: ErrInvalidArgument, wantReason: "invalid_range_request"},
		{name: "AC-47 empty set", ranges: nil, wantErr: ErrInvalidArgument, wantReason: "invalid_range_request"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := canonicalNamedRanges(test.ranges, 4)
			assertRangeError(t, err, test.wantErr, test.wantReason)
		})
	}
}

func TestCanonicalPoolDerivesFlatCIDRsFromRanges(t *testing.T) {
	t.Parallel()

	pool, err := canonicalPool(Pool{
		ID:     "root",
		Family: 4,
		CIDRs:  []netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")},
		Ranges: []NamedRange{
			{Name: "secondary", Request: RangeRequest{CIDR: netip.MustParsePrefix("198.51.100.0/24")}},
			{Name: "primary", Request: RangeRequest{CIDR: netip.MustParsePrefix("192.0.2.9/24")}},
		},
	})
	if err != nil {
		t.Fatalf("canonicalPool() unexpected error: %v", err)
	}

	wantCIDRs := []netip.Prefix{
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("198.51.100.0/24"),
	}
	if !slices.Equal(pool.CIDRs, wantCIDRs) {
		t.Fatalf("canonicalPool() CIDRs = %v, want %v", pool.CIDRs, wantCIDRs)
	}

	if pool.Ranges[0].Name != "primary" || pool.Ranges[1].Name != "secondary" {
		t.Fatalf("canonicalPool() range order = %v, want primary then secondary", pool.Ranges)
	}
}

func TestCanonicalPoolSynthesizesDefaultNamesForLegacyCIDRs(t *testing.T) {
	t.Parallel()

	pool, err := canonicalPool(Pool{
		ID:    "root",
		CIDRs: []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("192.0.2.0/24")},
	})
	if err != nil {
		t.Fatalf("canonicalPool() unexpected error: %v", err)
	}

	if got := []string{pool.Ranges[0].Name, pool.Ranges[1].Name}; !slices.Equal(got, []string{
		"cidr-v4-c0000200-18",
		"cidr-v4-c6336400-18",
	}) {
		t.Fatalf("canonicalPool() range names = %v", got)
	}
}

func TestCanonicalPoolRejectsExplicitEmptyNamedRangeSet(t *testing.T) {
	t.Parallel()

	_, err := canonicalPool(Pool{
		ID:     "root",
		Ranges: []NamedRange{},
		CIDRs:  []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")},
	})
	assertRangeError(t, err, ErrInvalidArgument, RangeReasonInvalidRequest)
}

func assertRangeError(t *testing.T, err, wantErr error, wantReason string) {
	t.Helper()

	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}

	var opErr *OpError
	if !errors.As(err, &opErr) {
		t.Fatalf("error type = %T, want *OpError", err)
	}

	if opErr.Reason != wantReason {
		t.Fatalf("error reason = %q, want %q", opErr.Reason, wantReason)
	}
}
