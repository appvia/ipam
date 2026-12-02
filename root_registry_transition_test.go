// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"net/netip"
	"testing"

	"github.com/appvia/ipam/storage/memory"
)

func TestRootRegistryTransitionAC10RetriesStaleVersions(t *testing.T) {
	t.Parallel()

	base := memory.New()

	initial, err := encodeRootPoolRegistry(rootPoolRegistry{Roots: []rootPoolRegistryEntry{
		{
			PoolID: "existing", Incarnation: "00000000000000000000000000000000", Family: 4,
			CIDRs: []netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")}, State: rootPoolStateActive,
		},
	}})
	if err != nil {
		t.Fatalf("encode initial registry: %v", err)
	}

	if _, err := base.CreateIfAbsent(t.Context(), rootPoolRegistryKey, initial); err != nil {
		t.Fatalf("seed initial registry: %v", err)
	}

	store := &staleRootRegistryStore{Storage: base}
	client := New(store, WithSleeper(noSleep))

	result, err := client.transitionRootPoolRegistry(t.Context(), rootRegistryTransition{
		Seed: func(context.Context) (rootPoolRegistry, error) {
			return rootPoolRegistry{}, nil
		},
		Apply: addTestRegistryEntry("alpha"),
	})
	if err != nil {
		t.Fatalf("transitionRootPoolRegistry() unexpected error: %v", err)
	}

	if len(result.Roots) != 3 || result.Roots[0].PoolID != "alpha" {
		t.Fatalf("transition result = %#v", result)
	}

	if got := store.registryPuts.Load(); got != 2 {
		t.Fatalf("registry PutIfMatch calls = %d, want 2", got)
	}

	stored, _, err := base.Get(t.Context(), rootPoolRegistryKey)
	if err != nil {
		t.Fatalf("read registry: %v", err)
	}

	decoded, err := decodeRootPoolRegistry(stored)
	if err != nil {
		t.Fatalf("decode registry: %v", err)
	}

	if len(decoded.Roots) != 3 {
		t.Fatalf("stored roots = %v, want existing, concurrent and alpha roots", decoded.Roots)
	}
}

func TestRootRegistryTransitionAC10RereadsUnknownConditionalWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		land        bool
		wantCreates int
		wantGets    int
	}{
		{name: "landed", land: true, wantCreates: 1, wantGets: 2},
		{name: "not landed", wantCreates: 2, wantGets: 3},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			base := memory.New()
			store := &unknownRootRegistryStore{Storage: base, landUnknownCreate: test.land}
			client := New(store, WithSleeper(noSleep))

			result, err := client.transitionRootPoolRegistry(t.Context(), rootRegistryTransition{
				Seed: func(context.Context) (rootPoolRegistry, error) {
					return rootPoolRegistry{}, nil
				},
				Apply: addTestRegistryEntry("alpha"),
			})
			if err != nil {
				t.Fatalf("transitionRootPoolRegistry() unexpected error: %v", err)
			}

			if len(result.Roots) != 1 || result.Roots[0].PoolID != "alpha" {
				t.Fatalf("transition result = %#v", result)
			}

			if got := store.creates.Load(); got != test.wantCreates {
				t.Fatalf("CreateIfAbsent calls = %d, want %d", got, test.wantCreates)
			}

			if got := store.gets.Load(); got != test.wantGets {
				t.Fatalf("Get calls = %d, want %d", got, test.wantGets)
			}
		})
	}
}

func TestRootRegistryTransitionAC15RereadsUnknownCASOwnership(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		land     bool
		wantPuts int
		wantGets int
	}{
		{name: "landed", land: true, wantPuts: 1, wantGets: 2},
		{name: "not landed", wantPuts: 2, wantGets: 3},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			base := memory.New()

			initial, err := encodeRootPoolRegistry(rootPoolRegistry{Roots: []rootPoolRegistryEntry{
				{
					PoolID: "existing", Incarnation: "00000000000000000000000000000000", Family: 4,
					CIDRs: []netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")}, State: rootPoolStateActive,
				},
				{
					PoolID: "retiring", Incarnation: "22222222222222222222222222222222", Family: 4,
					CIDRs: []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24")}, State: rootPoolStateActive,
				},
			}})
			if err != nil {
				t.Fatalf("encode initial registry: %v", err)
			}

			if _, err := base.CreateIfAbsent(t.Context(), rootPoolRegistryKey, initial); err != nil {
				t.Fatalf("seed initial registry: %v", err)
			}

			store := &unknownPutRootRegistryStore{Storage: base, landUnknownPut: test.land}
			client := New(store, WithSleeper(noSleep))

			result, err := client.transitionRootPoolRegistry(t.Context(), rootRegistryTransition{
				Apply: func(registry *rootPoolRegistry) (bool, error) {
					changed, err := addTestRegistryEntry("alpha")(registry)
					if err != nil {
						return false, err
					}

					for index := range registry.Roots {
						if registry.Roots[index].PoolID == "retiring" {
							registry.Roots[index].State = rootPoolStateDeleting

							return true, nil
						}
					}

					return changed, nil
				},
			})
			if err != nil {
				t.Fatalf("transitionRootPoolRegistry() unexpected error: %v", err)
			}

			if len(result.Roots) != 3 || result.Roots[0].PoolID != "alpha" {
				t.Fatalf("transition result = %#v", result)
			}

			wantOwnership := map[string]struct {
				incarnation string
				state       rootPoolState
			}{
				"alpha":    {incarnation: "11111111111111111111111111111111", state: rootPoolStatePending},
				"existing": {incarnation: "00000000000000000000000000000000", state: rootPoolStateActive},
				"retiring": {incarnation: "22222222222222222222222222222222", state: rootPoolStateDeleting},
			}
			for _, entry := range result.Roots {
				want, ok := wantOwnership[entry.PoolID]
				if !ok {
					t.Fatalf("unexpected root %q in transition result", entry.PoolID)
				}

				if entry.Incarnation != want.incarnation || entry.State != want.state {
					t.Fatalf(
						"root %q ownership = (%q, %q), want (%q, %q)",
						entry.PoolID,
						entry.Incarnation,
						entry.State,
						want.incarnation,
						want.state,
					)
				}
			}

			if got := store.puts.Load(); got != test.wantPuts {
				t.Fatalf("PutIfMatch calls = %d, want %d", got, test.wantPuts)
			}

			if got := store.gets.Load(); got != test.wantGets {
				t.Fatalf("Get calls = %d, want %d", got, test.wantGets)
			}
		})
	}
}
