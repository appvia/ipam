// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"errors"
	"net/netip"
	"slices"
	"testing"

	"github.com/appvia/ipam/internal/document"
)

func TestRootRegistryUpdatingCodecAC42RoundTripsExactOwner(t *testing.T) {
	t.Parallel()

	want := rootPoolRegistry{
		SchemaVersion: document.SchemaVersionV2, RangeMigration: rootPoolRangeMigrationComplete,
		Roots: []rootPoolRegistryEntry{{
			PoolID: "root", Incarnation: "11111111111111111111111111111111", Family: 4,
			CIDRs: testPrefixes("10.0.0.0/24"), State: rootPoolStateUpdating,
			UpdateID:         "22222222222222222222222222222222",
			SourceCIDRs:      testPrefixes("10.0.0.0/24"),
			DestinationCIDRs: testPrefixes("10.0.0.0/24", "10.0.1.0/24"),
		}},
	}

	data, err := encodeRootPoolRegistry(want)
	assertNoError(t, err)
	got, err := decodeRootPoolRegistry(data)
	assertNoError(t, err)

	if !rootPoolRegistriesEqual(got, want) {
		t.Fatalf("registry round trip = %#v, want %#v", got, want)
	}
}

func TestRootRegistryUpdatingCodecAC42RejectsIncompleteOwnership(t *testing.T) {
	t.Parallel()

	base := rootPoolRegistryEntry{
		PoolID: "root", Incarnation: "11111111111111111111111111111111", Family: 4,
		CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24")}, State: rootPoolStateUpdating,
		UpdateID:         "22222222222222222222222222222222",
		SourceCIDRs:      []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24")},
		DestinationCIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.1.0/24")},
	}

	tests := []struct {
		name   string
		mutate func(*rootPoolRegistryEntry)
	}{
		{name: "missing operation", mutate: func(entry *rootPoolRegistryEntry) { entry.UpdateID = "" }},
		{name: "missing source", mutate: func(entry *rootPoolRegistryEntry) { entry.SourceCIDRs = nil }},
		{name: "missing destination", mutate: func(entry *rootPoolRegistryEntry) { entry.DestinationCIDRs = nil }},
		{name: "wrong committed source", mutate: func(entry *rootPoolRegistryEntry) {
			entry.SourceCIDRs = []netip.Prefix{netip.MustParsePrefix("10.0.2.0/24")}
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			entry := base
			entry.SourceCIDRs = slices.Clone(base.SourceCIDRs)
			entry.DestinationCIDRs = slices.Clone(base.DestinationCIDRs)
			test.mutate(&entry)

			_, err := encodeRootPoolRegistry(rootPoolRegistry{
				SchemaVersion:  document.SchemaVersionV2,
				RangeMigration: rootPoolRangeMigrationComplete,
				Roots:          []rootPoolRegistryEntry{entry},
			})
			if !errors.Is(err, ErrInvalidArgument) {
				t.Fatalf("encode invalid updating registry error = %v, want ErrInvalidArgument", err)
			}
		})
	}
}
