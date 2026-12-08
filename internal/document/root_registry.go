// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package document

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"slices"
	"strings"
)

// EncodeRootPoolRegistry serializes one supported root pool registry.
func EncodeRootPoolRegistry(registry RootPoolRegistry) ([]byte, error) {
	if registry.SchemaVersion != SchemaVersionV1 && registry.SchemaVersion != SchemaVersionV2 {
		return nil, fmt.Errorf("schema_version %d: %w", registry.SchemaVersion, ErrUnsupportedSchema)
	}

	if registry.Kind != RootPoolRegistryKind {
		return nil, fmt.Errorf("kind %q, expected %q: %w", registry.Kind, RootPoolRegistryKind, ErrInvalidDocument)
	}

	if registry.Roots == nil {
		return nil, fmt.Errorf("root pool registry roots must be an array: %w", ErrInvalidDocument)
	}

	if registry.SchemaVersion == SchemaVersionV1 && registry.RangeMigration != "" {
		return nil, fmt.Errorf("v1 root pool registry cannot declare range_migration: %w", ErrInvalidDocument)
	}

	if registry.SchemaVersion == SchemaVersionV2 &&
		registry.RangeMigration != "in_progress" && registry.RangeMigration != "complete" {
		return nil, fmt.Errorf("v2 root pool registry range_migration is invalid: %w", ErrInvalidDocument)
	}

	registry.Roots = slices.Clone(registry.Roots)
	slices.SortFunc(registry.Roots, func(left, right RootPoolRegistryEntry) int {
		return bytes.Compare([]byte(left.PoolID), []byte(right.PoolID))
	})

	for index := range registry.Roots {
		entry := &registry.Roots[index]
		entry.CIDRs = sortedCIDRs(entry.CIDRs)
		entry.SourceCIDRs = sortedCIDRs(entry.SourceCIDRs)
		entry.DestinationCIDRs = sortedCIDRs(entry.DestinationCIDRs)
	}

	return encode(registry)
}

func sortedCIDRs(cidrs []string) []string {
	if cidrs == nil {
		return nil
	}

	result := slices.Clone(cidrs)
	slices.SortFunc(result, compareCIDRs)

	return result
}

// DecodeRootPoolRegistry strictly parses one supported root pool registry.
func DecodeRootPoolRegistry(data []byte) (RootPoolRegistry, error) {
	var header struct {
		SchemaVersion *int `json:"schema_version"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return RootPoolRegistry{}, fmt.Errorf("decode root pool registry envelope: %w: %w", err, ErrInvalidDocument)
	}

	if header.SchemaVersion == nil {
		return RootPoolRegistry{}, fmt.Errorf("missing schema_version: %w", ErrInvalidDocument)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var registry RootPoolRegistry
	if err := decoder.Decode(&registry); err != nil {
		return RootPoolRegistry{}, fmt.Errorf("decode root pool registry: %w: %w", err, ErrInvalidDocument)
	}

	if err := requireJSONEOF(decoder); err != nil {
		return RootPoolRegistry{}, err
	}

	if registry.SchemaVersion != SchemaVersionV1 && registry.SchemaVersion != SchemaVersionV2 {
		return RootPoolRegistry{}, fmt.Errorf("schema_version %d: %w", *header.SchemaVersion, ErrUnsupportedSchema)
	}

	if registry.Kind != RootPoolRegistryKind {
		return RootPoolRegistry{}, fmt.Errorf(
			"kind %q, expected %q: %w",
			registry.Kind,
			RootPoolRegistryKind,
			ErrInvalidDocument,
		)
	}

	if registry.Roots == nil {
		return RootPoolRegistry{}, fmt.Errorf("root pool registry roots must be an array: %w", ErrInvalidDocument)
	}

	if registry.SchemaVersion == SchemaVersionV1 && registry.RangeMigration != "" {
		return RootPoolRegistry{}, fmt.Errorf(
			"v1 root pool registry cannot declare range_migration: %w", ErrInvalidDocument,
		)
	}

	if registry.SchemaVersion == SchemaVersionV2 &&
		registry.RangeMigration != "in_progress" && registry.RangeMigration != "complete" {
		return RootPoolRegistry{}, fmt.Errorf(
			"v2 root pool registry range_migration is invalid: %w", ErrInvalidDocument,
		)
	}

	return registry, nil
}

func compareCIDRs(left, right string) int {
	leftPrefix, leftErr := netip.ParsePrefix(left)
	rightPrefix, rightErr := netip.ParsePrefix(right)

	if leftErr != nil || rightErr != nil {
		if leftErr == nil {
			return -1
		}

		if rightErr == nil {
			return 1
		}

		return strings.Compare(left, right)
	}

	if comparison := leftPrefix.Addr().Compare(rightPrefix.Addr()); comparison != 0 {
		return comparison
	}

	if leftPrefix.Bits() != rightPrefix.Bits() {
		return leftPrefix.Bits() - rightPrefix.Bits()
	}

	return strings.Compare(left, right)
}

func requireJSONEOF(decoder *json.Decoder) error {
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("decode root pool registry: trailing JSON value: %w", ErrInvalidDocument)
		}

		return fmt.Errorf("decode root pool registry: %w: %w", err, ErrInvalidDocument)
	}

	return nil
}
