// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"errors"
	"net/netip"
	"slices"
	"testing"
)

func TestDefaultRangeName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cidr netip.Prefix
		want string
	}{
		{
			name: "AC-34 IPv4 canonical bytes and prefix",
			cidr: netip.MustParsePrefix("198.51.100.42/24"),
			want: "cidr-v4-c6336400-18",
		},
		{
			name: "AC-34 mapped IPv4 uses unwrapped bytes",
			cidr: netip.MustParsePrefix("::ffff:198.51.100.42/120"),
			want: "cidr-v4-c6336400-18",
		},
		{
			name: "AC-34 IPv6 canonical bytes and prefix",
			cidr: netip.MustParsePrefix("2001:db8::1234/32"),
			want: "cidr-v6-20010db8000000000000000000000000-20",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := DefaultRangeName(test.cidr)
			if err != nil {
				t.Fatalf("DefaultRangeName() unexpected error: %v", err)
			}

			if got != test.want {
				t.Fatalf("DefaultRangeName() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestDefaultRangeNameRejectsInvalidPrefix(t *testing.T) {
	t.Parallel()

	for _, cidr := range []netip.Prefix{{}, netip.MustParsePrefix("::ffff:192.0.2.0/95")} {
		if _, err := DefaultRangeName(cidr); !errors.Is(err, ErrInvalidCIDR) {
			t.Errorf("DefaultRangeName(%q) error = %v, want ErrInvalidCIDR", cidr, err)
		}
	}
}

func TestDefaultRangeNamesDoNotDependOnEntryOrder(t *testing.T) {
	t.Parallel()

	first := []NamedRange{
		{Name: "secondary", Request: RangeRequest{CIDR: netip.MustParsePrefix("198.51.100.0/24")}},
		{Name: "primary", Request: RangeRequest{CIDR: netip.MustParsePrefix("192.0.2.0/24")}},
	}
	second := []NamedRange{first[1], first[0]}

	derive := func(ranges []NamedRange) []string {
		t.Helper()

		canonical, err := canonicalNamedRanges(ranges, 4)
		if err != nil {
			t.Fatalf("canonicalNamedRanges() unexpected error: %v", err)
		}

		names := make([]string, len(canonical))
		for index, entry := range canonical {
			name, nameErr := DefaultRangeName(entry.Request.CIDR)
			if nameErr != nil {
				t.Fatalf("DefaultRangeName() unexpected error: %v", nameErr)
			}

			names[index] = name
		}

		return names
	}

	if got, reordered := derive(first), derive(second); !slices.Equal(got, reordered) {
		t.Fatalf("default names differ by order: %v != %v", got, reordered)
	}
}
