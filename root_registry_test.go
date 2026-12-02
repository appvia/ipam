// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"reflect"
	"strings"
	"testing"

	"github.com/appvia/ipam/storage/memory"
)

func TestRootRegistryCodecAC15RoundTripsLifecycleOwnership(t *testing.T) {
	t.Parallel()

	registry := rootPoolRegistry{Roots: []rootPoolRegistryEntry{
		{
			PoolID: "zeta", Incarnation: "33333333333333333333333333333333", Family: 6,
			CIDRs: []netip.Prefix{netip.MustParsePrefix("2001:db8:2::/64")}, State: rootPoolStateDeleting,
		},
		{
			PoolID: "alpha", Incarnation: "11111111111111111111111111111111", Family: 4,
			CIDRs: []netip.Prefix{
				netip.MustParsePrefix("10.2.0.0/16"),
				netip.MustParsePrefix("10.1.0.0/16"),
			},
			State: rootPoolStatePending,
		},
		{
			PoolID: "middle", Incarnation: "22222222222222222222222222222222", Family: 4,
			CIDRs: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}, State: rootPoolStateActive,
		},
	}}

	encoded, err := encodeRootPoolRegistry(registry)
	if err != nil {
		t.Fatalf("encodeRootPoolRegistry() unexpected error: %v", err)
	}

	decoded, err := decodeRootPoolRegistry(encoded)
	if err != nil {
		t.Fatalf("decodeRootPoolRegistry() unexpected error: %v", err)
	}

	if got := []string{decoded.Roots[0].PoolID, decoded.Roots[1].PoolID, decoded.Roots[2].PoolID}; !reflect.DeepEqual(got, []string{"alpha", "middle", "zeta"}) {
		t.Fatalf("root order = %v, want sorted pool IDs", got)
	}

	if got := decoded.Roots[0].CIDRs; !reflect.DeepEqual(got, []netip.Prefix{
		netip.MustParsePrefix("10.1.0.0/16"),
		netip.MustParsePrefix("10.2.0.0/16"),
	}) {
		t.Fatalf("CIDR order = %v, want sorted canonical CIDRs", got)
	}

	for _, state := range []rootPoolState{rootPoolStatePending, rootPoolStateActive, rootPoolStateDeleting} {
		found := false

		for _, entry := range decoded.Roots {
			if entry.State == state {
				found = true
				break
			}
		}

		if !found {
			t.Fatalf("state %q was not retained", state)
		}
	}

	reencoded, err := encodeRootPoolRegistry(decoded)
	if err != nil {
		t.Fatalf("encodeRootPoolRegistry() after decode unexpected error: %v", err)
	}

	if !bytes.Equal(reencoded, encoded) {
		t.Fatalf("root registry round trip changed bytes:\nfirst:\n%s\nsecond:\n%s", encoded, reencoded)
	}
}

func TestRootRegistryCodecAC10RejectsInvalidStateWithoutWriting(t *testing.T) {
	t.Parallel()

	valid := `{
  "schema_version": 1,
  "kind": "root_pool_registry",
  "roots": [
    {
      "pool_id": "alpha",
      "incarnation": "11111111111111111111111111111111",
      "family": 4,
      "cidrs": ["192.0.2.0/24"],
      "state": "active"
    }
  ]
}`

	tests := []struct {
		name        string
		data        string
		errIs       error
		errContains string
	}{
		{name: "unsupported schema", data: strings.Replace(valid, `"schema_version": 1`, `"schema_version": 2`, 1), errIs: ErrUnsupportedSchema, errContains: "unsupported schema"},
		{name: "missing schema", data: strings.Replace(valid, `  "schema_version": 1,
`, "", 1), errIs: ErrInvalidArgument, errContains: "missing schema_version"},
		{name: "malformed JSON", data: `{`, errIs: ErrInvalidArgument, errContains: "decode"},
		{name: "wrong kind", data: strings.Replace(valid, "root_pool_registry", "pool", 1), errIs: ErrInvalidArgument, errContains: "kind"},
		{name: "unknown field", data: strings.Replace(valid, `"roots":`, `"owner": "ignored", "roots":`, 1), errIs: ErrInvalidArgument, errContains: "unknown field"},
		{name: "missing roots", data: `{"schema_version":1,"kind":"root_pool_registry"}`, errIs: ErrInvalidArgument, errContains: "roots"},
		{name: "duplicate IDs", data: strings.Replace(valid, `  ]
}`, `,    {
      "pool_id": "alpha",
      "incarnation": "22222222222222222222222222222222",
      "family": 4,
      "cidrs": ["198.51.100.0/24"],
      "state": "pending"
    }
  ]
}`, 1), errIs: ErrInvalidArgument, errContains: "duplicate"},
		{name: "invalid pool ID", data: strings.Replace(valid, `"alpha"`, `".alpha"`, 1), errIs: ErrInvalidArgument, errContains: "pool ID"},
		{name: "invalid incarnation", data: strings.Replace(valid, `"11111111111111111111111111111111"`, `"incarnation-a"`, 1), errIs: ErrInvalidArgument, errContains: "incarnation"},
		{name: "invalid family", data: strings.Replace(valid, `"family": 4`, `"family": 5`, 1), errIs: ErrInvalidCIDR, errContains: "family"},
		{name: "family mismatch", data: strings.Replace(valid, `"family": 4`, `"family": 6`, 1), errIs: ErrInvalidCIDR, errContains: "family"},
		{name: "invalid CIDR", data: strings.Replace(valid, `"192.0.2.0/24"`, `"not-a-cidr"`, 1), errIs: ErrInvalidCIDR, errContains: "CIDR"},
		{name: "noncanonical CIDR", data: strings.Replace(valid, `"192.0.2.0/24"`, `"192.0.2.7/24"`, 1), errIs: ErrInvalidCIDR, errContains: "CIDR"},
		{name: "missing CIDRs", data: strings.Replace(valid, `"cidrs": ["192.0.2.0/24"],`, "", 1), errIs: ErrInvalidCIDR, errContains: "CIDRs"},
		{name: "overlapping CIDRs", data: strings.Replace(valid, `"cidrs": ["192.0.2.0/24"]`, `"cidrs": ["192.0.2.0/24", "192.0.2.0/25"]`, 1), errIs: ErrInvalidCIDR, errContains: "overlap"},
		{name: "invalid lifecycle state", data: strings.Replace(valid, `"active"`, `"created"`, 1), errIs: ErrInvalidArgument, errContains: "lifecycle state"},
		{
			name: "noncanonical ordering",
			data: `{
  "schema_version": 1,
  "kind": "root_pool_registry",
  "roots": [
    {
      "pool_id": "zeta",
      "incarnation": "22222222222222222222222222222222",
      "family": 4,
      "cidrs": ["198.51.100.0/24", "192.0.2.0/24"],
      "state": "active"
    },
    {
      "pool_id": "alpha",
      "incarnation": "11111111111111111111111111111111",
      "family": 4,
      "cidrs": ["203.0.113.0/24"],
      "state": "pending"
    }
  ]
}`,
			errIs:       ErrInvalidArgument,
			errContains: "ordering",
		},
	}

	for _, test := range tests {
		t.Run("AC-10 "+test.name, func(t *testing.T) {
			t.Parallel()

			store := memory.New()

			original := []byte(test.data)
			if _, err := store.CreateIfAbsent(t.Context(), rootPoolRegistryKey, original); err != nil {
				t.Fatalf("seed registry: %v", err)
			}

			client := New(store, WithSleeper(noSleep))

			_, err := client.transitionRootPoolRegistry(t.Context(), rootRegistryTransition{
				Seed: func(context.Context) (rootPoolRegistry, error) {
					return rootPoolRegistry{}, errors.New("seed must not be used for an existing key")
				},
				Apply: func(*rootPoolRegistry) (bool, error) {
					return true, nil
				},
			})
			if !errors.Is(err, test.errIs) {
				t.Fatalf("transition error = %v, want %v", err, test.errIs)
			}

			if test.errContains != "" && !strings.Contains(err.Error(), test.errContains) {
				t.Fatalf("transition error = %v, want text %q", err, test.errContains)
			}

			stored, _, getErr := store.Get(t.Context(), rootPoolRegistryKey)
			if getErr != nil {
				t.Fatalf("read registry: %v", getErr)
			}

			if !bytes.Equal(stored, original) {
				t.Fatalf("invalid registry bytes changed:\nwant:\n%s\ngot:\n%s", original, stored)
			}
		})
	}
}
