// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package document

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

// EncodeRootPoolRegistry serializes one version 1 root pool registry.
func EncodeRootPoolRegistry(registry RootPoolRegistry) ([]byte, error) {
	if registry.SchemaVersion != SchemaVersionV1 {
		return nil, fmt.Errorf("schema_version %d: %w", registry.SchemaVersion, ErrUnsupportedSchema)
	}

	if registry.Kind != RootPoolRegistryKind {
		return nil, fmt.Errorf("kind %q, expected %q: %w", registry.Kind, RootPoolRegistryKind, ErrInvalidDocument)
	}

	if registry.Roots == nil {
		return nil, fmt.Errorf("root pool registry roots must be an array: %w", ErrInvalidDocument)
	}

	registry.Roots = slices.Clone(registry.Roots)
	slices.SortFunc(registry.Roots, func(left, right RootPoolRegistryEntry) int {
		return bytes.Compare([]byte(left.PoolID), []byte(right.PoolID))
	})

	for index := range registry.Roots {
		registry.Roots[index].CIDRs = slices.Clone(registry.Roots[index].CIDRs)
		slices.Sort(registry.Roots[index].CIDRs)
	}

	return encode(registry)
}

// DecodeRootPoolRegistry strictly parses one version 1 root pool registry.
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

	if registry.SchemaVersion != SchemaVersionV1 {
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

	return registry, nil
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
