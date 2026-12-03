// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/appvia/ipam/storage"
	"github.com/appvia/ipam/storage/memory"
)

type rootDiagnosticRecordingStore struct {
	storage.Storage
	writes int
}

func (store *rootDiagnosticRecordingStore) CreateIfAbsent(
	ctx context.Context,
	key string,
	data []byte,
) (storage.Version, error) {
	store.writes++

	return store.Storage.CreateIfAbsent(ctx, key, data)
}

func (store *rootDiagnosticRecordingStore) PutIfMatch(
	ctx context.Context,
	key string,
	data []byte,
	version storage.Version,
) (storage.Version, error) {
	store.writes++

	return store.Storage.PutIfMatch(ctx, key, data, version)
}

func (store *rootDiagnosticRecordingStore) DeleteIfMatch(
	ctx context.Context,
	key string,
	version storage.Version,
) error {
	store.writes++

	return store.Storage.DeleteIfMatch(ctx, key, version)
}

func TestDiagnoseRootPoolsAC9ReportsDeterministicOverlaps(t *testing.T) {
	t.Parallel()

	fixtures := []struct {
		name        string
		left, right string
	}{
		{"IPv4 equal", "10.0.0.0/24", "10.0.0.0/24"},
		{"IPv4 nested", "10.0.0.0/24", "10.0.0.64/26"},
		{"IPv4 enclosing", "10.0.0.0/20", "10.0.1.0/24"},
		{"IPv4 partial A", "10.0.0.0/23", "10.0.1.0/24"},
		{"IPv4 partial B", "10.0.2.0/24", "10.0.0.0/22"},
		{"IPv4 exact mapped", "192.0.2.0/24", "192.0.2.0/25"},
		{"IPv6 equal", "2001:db8::/64", "2001:db8::/64"},
		{"IPv6 nested", "2001:db8:1::/48", "2001:db8:1:1::/64"},
		{"IPv6 enclosing", "2001:db8:2::/48", "2001:db8:2:7::/64"},
		{"IPv6 partial A", "2001:db8:3::/48", "2001:db8:3:1::/64"},
		{"IPv6 partial B", "2001:db8:4::/64", "2001:db8:4::/60"},
		{"IPv6 exact mapped", "2001:db8:5::/96", "2001:db8:5::/112"},
	}

	for _, fixture := range fixtures {
		t.Run("AC-9 "+fixture.name, func(t *testing.T) {
			store := seedRootDiagnosticStore(t, []diagnosticRoot{
				{id: "alpha", cidrs: []string{fixture.left}},
				{id: "bravo", cidrs: []string{fixture.right}},
			})
			recording := &rootDiagnosticRecordingStore{Storage: store}

			diagnostics, err := New(recording).DiagnoseRootPools(t.Context())
			if err != nil {
				t.Fatalf("DiagnoseRootPools() unexpected error: %v", err)
			}

			var overlaps []RootPoolDiagnostic

			for _, diagnostic := range diagnostics {
				if diagnostic.Check == "root-overlap" {
					overlaps = append(overlaps, diagnostic)
				}
			}

			if len(overlaps) != 1 {
				t.Fatalf("overlap diagnostics = %+v, want one", diagnostics)
			}

			if got := overlaps[0].PoolIDs; !slices.Equal(got, []string{"alpha", "bravo"}) {
				t.Fatalf("overlap pool IDs = %v, want both synthetic IDs", got)
			}

			if recording.writes != 0 {
				t.Fatalf("diagnosis mutation calls = %d, want zero", recording.writes)
			}
		})
	}
}

func TestDiagnoseRootPoolsAC9AC10HasNoFalsePositives(t *testing.T) {
	t.Parallel()

	fixtures := []struct {
		name  string
		roots []diagnosticRoot
	}{
		{"empty", nil},
		{"IPv4 adjacent low", []diagnosticRoot{{"alpha", []string{"192.0.2.0/25"}}, {"bravo", []string{"192.0.2.128/25"}}}},
		{"IPv4 adjacent high", []diagnosticRoot{{"alpha", []string{"198.51.100.0/25"}}, {"bravo", []string{"198.51.100.128/25"}}}},
		{"IPv4 separate", []diagnosticRoot{{"alpha", []string{"192.0.2.0/24"}}, {"bravo", []string{"198.51.100.0/24"}}}},
		{"IPv4 sparse", []diagnosticRoot{{"alpha", []string{"10.0.0.0/24"}}, {"bravo", []string{"10.0.2.0/24"}}}},
		{"IPv6 adjacent low", []diagnosticRoot{{"alpha", []string{"2001:db8::/65"}}, {"bravo", []string{"2001:db8:0:0:8000::/65"}}}},
		{"IPv6 adjacent high", []diagnosticRoot{{"alpha", []string{"2001:db8:1::/64"}}, {"bravo", []string{"2001:db8:2::/64"}}}},
		{"IPv6 separate", []diagnosticRoot{{"alpha", []string{"2001:db8:3::/48"}}, {"bravo", []string{"2001:db8:5::/48"}}}},
		{"cross family", []diagnosticRoot{{"alpha", []string{"10.0.0.0/8"}}, {"bravo", []string{"2001:db8::/32"}}}},
		{"multi CIDR disjoint", []diagnosticRoot{{"alpha", []string{"10.0.0.0/24", "10.0.2.0/24"}}, {"bravo", []string{"10.0.1.0/24", "10.0.3.0/24"}}}},
		{"three disjoint roots", []diagnosticRoot{{"alpha", []string{"10.0.0.0/24"}}, {"bravo", []string{"10.0.1.0/24"}}, {"charlie", []string{"10.0.2.0/24"}}}},
		{"IPv4 and IPv6 sets", []diagnosticRoot{{"alpha", []string{"192.0.2.0/25"}}, {"bravo", []string{"192.0.2.128/25"}}, {"charlie", []string{"2001:db8::/64"}}}},
	}

	for _, fixture := range fixtures {
		t.Run("NFR-4 "+fixture.name, func(t *testing.T) {
			store := seedRootDiagnosticStore(t, fixture.roots)

			diagnostics, err := New(&rootDiagnosticRecordingStore{Storage: store}).DiagnoseRootPools(t.Context())
			if err != nil {
				t.Fatalf("DiagnoseRootPools() unexpected error: %v", err)
			}

			if len(diagnostics) != 0 {
				t.Fatalf("diagnostics = %+v, want no overlap or registry failure", diagnostics)
			}
		})
	}
}

func TestDiagnoseRootPoolsAC10ReportsRegistryInconsistency(t *testing.T) {
	t.Parallel()

	root := diagnosticRoot{id: "alpha", cidrs: []string{"192.0.2.0/24"}}

	t.Run("absent without roots", func(t *testing.T) {
		diagnostics, err := New(memory.New()).DiagnoseRootPools(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		if len(diagnostics) != 0 {
			t.Fatalf("diagnostics = %+v, want no inconsistency", diagnostics)
		}
	})

	t.Run("absent with roots", func(t *testing.T) {
		base := memory.New()
		seedDiagnosticRoot(t, base, root, "11111111111111111111111111111111")
		recording := &rootDiagnosticRecordingStore{Storage: base}

		diagnostics, err := New(recording).DiagnoseRootPools(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		assertRootRegistryDiagnostic(t, diagnostics, "absent", RootPoolDiagnosticSeverityFail)

		if recording.writes != 0 {
			t.Fatalf("diagnosis mutation calls = %d, want zero", recording.writes)
		}
	})

	for _, test := range []struct {
		name     string
		change   func(rootPoolRegistryEntry) rootPoolRegistryEntry
		text     string
		severity RootPoolDiagnosticSeverity
	}{
		{"incarnation mismatch", func(entry rootPoolRegistryEntry) rootPoolRegistryEntry {
			entry.Incarnation = "22222222222222222222222222222222"

			return entry
		}, "does not match", RootPoolDiagnosticSeverityFail},
		{"CIDR mismatch", func(entry rootPoolRegistryEntry) rootPoolRegistryEntry {
			entry.CIDRs = []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24")}

			return entry
		}, "does not match", RootPoolDiagnosticSeverityFail},
		{"pending uncertainty", func(entry rootPoolRegistryEntry) rootPoolRegistryEntry {
			entry.State = rootPoolStatePending

			return entry
		}, "pending", RootPoolDiagnosticSeverityWarn},
		{"deleting uncertainty", func(entry rootPoolRegistryEntry) rootPoolRegistryEntry {
			entry.State = rootPoolStateDeleting

			return entry
		}, "deleting", RootPoolDiagnosticSeverityWarn},
	} {
		t.Run(test.name, func(t *testing.T) {
			base := seedRootDiagnosticStore(t, []diagnosticRoot{root})
			registry := readRootRegistryForTest(t, base)
			registry.Roots[0] = test.change(registry.Roots[0])
			replaceRootRegistryForDiagnosticTest(t, base, registry)

			diagnostics, err := New(base).DiagnoseRootPools(t.Context())
			if err != nil {
				t.Fatal(err)
			}

			assertRootRegistryDiagnostic(t, diagnostics, test.text, test.severity)
		})
	}

	t.Run("missing membership", func(t *testing.T) {
		base := seedRootDiagnosticStore(t, []diagnosticRoot{root})
		replaceRootRegistryForDiagnosticTest(t, base, rootPoolRegistry{Roots: []rootPoolRegistryEntry{}})

		diagnostics, err := New(base).DiagnoseRootPools(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		assertRootRegistryDiagnostic(t, diagnostics, "missing", RootPoolDiagnosticSeverityFail)
	})
}

func TestDiagnoseRootPoolsAC10RejectsCorruptStoredStateWithoutWrites(t *testing.T) {
	t.Parallel()

	valid := `{"schema_version":1,"kind":"root_pool_registry","roots":[{"pool_id":"alpha","incarnation":"11111111111111111111111111111111","family":4,"cidrs":["192.0.2.0/24"],"state":"active"}]}`
	fixtures := []struct {
		name string
		data string
		want error
	}{
		{"unsupported", strings.Replace(valid, `"schema_version":1`, `"schema_version":2`, 1), ErrUnsupportedSchema},
		{"malformed", `{`, ErrInvalidArgument},
		{"duplicate", `{"schema_version":1,"kind":"root_pool_registry","roots":[{"pool_id":"alpha","incarnation":"11111111111111111111111111111111","family":4,"cidrs":["192.0.2.0/24"],"state":"active"},{"pool_id":"alpha","incarnation":"22222222222222222222222222222222","family":4,"cidrs":["198.51.100.0/24"],"state":"pending"}]}`, ErrInvalidArgument},
	}

	for _, fixture := range fixtures {
		t.Run("AC-10 "+fixture.name, func(t *testing.T) {
			base := memory.New()
			if _, err := base.CreateIfAbsent(t.Context(), rootPoolRegistryKey, []byte(fixture.data)); err != nil {
				t.Fatal(err)
			}

			recording := &rootDiagnosticRecordingStore{Storage: base}

			diagnostics, err := New(recording).DiagnoseRootPools(t.Context())
			if !errors.Is(err, fixture.want) {
				t.Fatalf("DiagnoseRootPools() error = %v, want %v", err, fixture.want)
			}

			if diagnostics != nil {
				t.Fatalf("diagnostics = %+v, want nil after read/decode failure", diagnostics)
			}

			if recording.writes != 0 {
				t.Fatalf("diagnosis mutation calls = %d, want zero", recording.writes)
			}
		})
	}
}

type diagnosticRoot struct {
	id    string
	cidrs []string
}

func seedRootDiagnosticStore(t *testing.T, roots []diagnosticRoot) *memory.Store {
	t.Helper()

	store := memory.New()
	registry := rootPoolRegistry{Roots: make([]rootPoolRegistryEntry, 0, len(roots))}

	for index, root := range roots {
		incarnation := fmt.Sprintf("%032x", index+1)
		pool := seedDiagnosticRoot(t, store, root, incarnation)
		registry.Roots = append(registry.Roots, rootPoolRegistryEntry{
			PoolID:      pool.ID,
			Incarnation: incarnation,
			Family:      pool.Family,
			CIDRs:       slices.Clone(pool.CIDRs),
			State:       rootPoolStateActive,
		})
	}

	data, err := encodeRootPoolRegistry(registry)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.CreateIfAbsent(t.Context(), rootPoolRegistryKey, data); err != nil {
		t.Fatal(err)
	}

	return store
}

func seedDiagnosticRoot(t *testing.T, store storage.Storage, root diagnosticRoot, incarnation string) Pool {
	t.Helper()

	cidrs := make([]netip.Prefix, len(root.cidrs))
	for index, raw := range root.cidrs {
		cidrs[index] = netip.MustParsePrefix(raw)
	}

	pool, err := canonicalPool(Pool{ID: root.id, CIDRs: cidrs})
	if err != nil {
		t.Fatal(err)
	}

	seedLegacyRootPoolForTest(t, store, pool, incarnation)

	return pool
}

func replaceRootRegistryForDiagnosticTest(t *testing.T, store storage.Storage, registry rootPoolRegistry) {
	t.Helper()

	data, err := encodeRootPoolRegistry(registry)
	if err != nil {
		t.Fatal(err)
	}

	_, version, err := store.Get(t.Context(), rootPoolRegistryKey)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.PutIfMatch(t.Context(), rootPoolRegistryKey, data, version); err != nil {
		t.Fatal(err)
	}
}

func assertRootRegistryDiagnostic(
	t *testing.T,
	diagnostics []RootPoolDiagnostic,
	text string,
	severity RootPoolDiagnosticSeverity,
) {
	t.Helper()

	for _, diagnostic := range diagnostics {
		if diagnostic.Check == "root-registry" && strings.Contains(diagnostic.Detail, text) {
			if diagnostic.Severity != severity {
				t.Fatalf("diagnostic severity = %q, want %q", diagnostic.Severity, severity)
			}

			return
		}
	}

	t.Fatalf("diagnostics = %+v, want root-registry detail containing %q", diagnostics, text)
}
