// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/appvia/ipam/storage"
)

// RootPoolDiagnostic describes one root-overlap or registry inconsistency.
// PoolIDs is sorted and never contains an invalid pool identifier.
type RootPoolDiagnostic struct {
	Check    string
	PoolIDs  []string
	Severity RootPoolDiagnosticSeverity
	Detail   string
}

// RootPoolDiagnosticSeverity classifies how an operator should treat a
// root-pool diagnostic. Diagnostics with unrecognized values fail closed.
type RootPoolDiagnosticSeverity string

const (
	RootPoolDiagnosticSeverityFail RootPoolDiagnosticSeverity = "fail"
	RootPoolDiagnosticSeverityWarn RootPoolDiagnosticSeverity = "warn"
)

// DiagnoseRootPools recovers abandoned range updates before comparing usable
// roots with the overlap registry.
func (client *Client) DiagnoseRootPools(ctx context.Context) ([]RootPoolDiagnostic, error) {
	if err := validateClient(client); err != nil {
		return nil, err
	}

	roots, err := client.usableRootPoolSnapshot(ctx)
	if err != nil {
		return nil, err
	}

	diagnostics := diagnoseRootPoolOverlaps(roots)

	data, _, err := client.store.Get(ctx, rootPoolRegistryKey)
	if errors.Is(err, storage.ErrNotFound) {
		if len(roots) == 0 {
			return diagnostics, nil
		}

		return append(diagnostics, RootPoolDiagnostic{
			Check:    "root-registry",
			PoolIDs:  rootPoolSnapshotIDs(roots),
			Severity: RootPoolDiagnosticSeverityFail,
			Detail:   "root registry is absent with usable root pools",
		}), nil
	}

	if err != nil {
		return nil, fmt.Errorf("read root pool registry: %w", err)
	}

	registry, err := decodeRootPoolRegistry(data)
	if err != nil {
		return nil, err
	}

	recovered, err := client.recoverRootPoolRangeUpdatesFromRegistry(ctx, registry)
	if err != nil {
		return nil, err
	}

	if recovered {
		data, _, err = client.store.Get(ctx, rootPoolRegistryKey)
		if err != nil {
			return nil, fmt.Errorf("read recovered root pool registry: %w", err)
		}

		registry, err = decodeRootPoolRegistry(data)
		if err != nil {
			return nil, err
		}

		roots, err = client.usableRootPoolSnapshot(ctx)
		if err != nil {
			return nil, err
		}

		diagnostics = diagnoseRootPoolOverlaps(roots)
	}

	return append(diagnostics, diagnoseRootRegistry(roots, registry)...), nil
}

func (client *Client) usableRootPoolSnapshot(ctx context.Context) ([]poolDocument, error) {
	documents, unsupported, err := client.listUsablePoolDocuments(ctx)
	if err != nil {
		return nil, err
	}

	if len(unsupported) > 0 {
		return nil, &UnsupportedPoolsError{PoolIDs: unsupported}
	}

	roots := make([]poolDocument, 0, len(documents))

	for _, document := range documents {
		if document.pool.Parent != nil {
			continue
		}

		roots = append(roots, *document.pool)
	}

	return roots, nil
}

func diagnoseRootPoolOverlaps(roots []poolDocument) []RootPoolDiagnostic {
	var diagnostics []RootPoolDiagnostic

	for leftIndex, left := range roots {
		for _, right := range roots[leftIndex+1:] {
			if !rootPoolEntriesOverlap(rootPoolEntryFromDocument(left), rootPoolEntryFromDocument(right)) {
				continue
			}

			diagnostics = append(diagnostics, RootPoolDiagnostic{
				Check:    "root-overlap",
				PoolIDs:  []string{left.ID, right.ID},
				Severity: RootPoolDiagnosticSeverityFail,
				Detail: fmt.Sprintf(
					"usable root pools %s and %s overlap in address family %d",
					left.ID,
					right.ID,
					left.Family,
				),
			})
		}
	}

	return diagnostics
}

func diagnoseRootRegistry(roots []poolDocument, registry rootPoolRegistry) []RootPoolDiagnostic {
	rootByID := make(map[string]poolDocument, len(roots))
	for _, root := range roots {
		rootByID[root.ID] = root
	}

	var diagnostics []RootPoolDiagnostic

	registryIDs := make(map[string]struct{}, len(registry.Roots))
	for _, entry := range registry.Roots {
		registryIDs[entry.PoolID] = struct{}{}
		root, present := rootByID[entry.PoolID]

		if entry.State == rootPoolStatePending || entry.State == rootPoolStateDeleting ||
			entry.State == rootPoolStateUpdating {
			diagnostics = append(diagnostics, RootPoolDiagnostic{
				Check:    "root-registry",
				PoolIDs:  []string{entry.PoolID},
				Severity: RootPoolDiagnosticSeverityWarn,
				Detail: fmt.Sprintf(
					"root registry entry for %s is %s; state may be in progress or interrupted and the range remains reserved",
					entry.PoolID,
					entry.State,
				),
			})

			continue
		}

		if !present {
			diagnostics = append(diagnostics, RootPoolDiagnostic{
				Check:    "root-registry",
				PoolIDs:  []string{entry.PoolID},
				Severity: RootPoolDiagnosticSeverityFail,
				Detail:   "active root registry entry has no usable root pool",
			})

			continue
		}

		if entry.Incarnation != root.Incarnation || entry.Family != root.Family ||
			!slices.Equal(entry.CIDRs, root.CIDRs) {
			diagnostics = append(diagnostics, RootPoolDiagnostic{
				Check:    "root-registry",
				PoolIDs:  []string{entry.PoolID},
				Severity: RootPoolDiagnosticSeverityFail,
				Detail:   "active root registry entry does not match usable root pool",
			})
		}
	}

	for _, root := range roots {
		if _, present := registryIDs[root.ID]; present {
			continue
		}

		diagnostics = append(diagnostics, RootPoolDiagnostic{
			Check:    "root-registry",
			PoolIDs:  []string{root.ID},
			Severity: RootPoolDiagnosticSeverityFail,
			Detail:   "usable root pool is missing from the root registry",
		})
	}

	return diagnostics
}

func rootPoolEntryFromDocument(pool poolDocument) rootPoolRegistryEntry {
	return rootPoolRegistryEntry{
		PoolID:      pool.ID,
		Incarnation: pool.Incarnation,
		Family:      pool.Family,
		CIDRs:       slices.Clone(pool.CIDRs),
		State:       rootPoolStateActive,
	}
}

func rootPoolSnapshotIDs(roots []poolDocument) []string {
	ids := make([]string, len(roots))
	for index, root := range roots {
		ids[index] = root.ID
	}

	slices.Sort(ids)

	return ids
}
