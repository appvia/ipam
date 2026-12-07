// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package document

import (
	"bytes"
	"encoding/json"
	"fmt"
)

type poolV3 struct {
	SchemaVersion  int               `json:"schema_version"`
	Kind           string            `json:"kind"`
	PoolID         string            `json:"pool_id"`
	Incarnation    string            `json:"incarnation"`
	Family         int               `json:"family"`
	Parent         *Parent           `json:"parent"`
	Description    string            `json:"description"`
	Labels         map[string]string `json:"labels"`
	Strategy       string            `json:"strategy"`
	MigrationCIDRs []string          `json:"migration_cidrs"`
}

type allocationsV4 struct {
	SchemaVersion int                   `json:"schema_version"`
	Kind          string                `json:"kind"`
	PoolID        string                `json:"pool_id"`
	Incarnation   string                `json:"incarnation"`
	Ranges        map[string]Range      `json:"ranges"`
	RangeRevision string                `json:"range_revision"`
	Allocations   map[string]Allocation `json:"allocations"`
	Cooldown      *Cooldown             `json:"cooldown"`
	Released      map[string]string     `json:"released"`
}

// EncodePoolV3 serializes one strict version 3 pool marker. CIDRs are frozen
// migration evidence and are never encoded as an authoritative cidrs field.
func EncodePoolV3(pool Pool) ([]byte, error) {
	if pool.SchemaVersion != SchemaVersionV3 {
		return nil, fmt.Errorf("schema_version %d: %w", pool.SchemaVersion, ErrUnsupportedSchema)
	}

	if err := validateEnvelope(
		pool.SchemaVersion, pool.Kind, pool.PoolID, poolKind, pool.PoolID,
	); err != nil {
		return nil, err
	}

	if pool.Strategy == "" {
		return nil, fmt.Errorf("v3 pool strategy is required: %w", ErrInvalidDocument)
	}

	if pool.MigrationCIDRs == nil {
		return nil, fmt.Errorf("v3 pool migration_cidrs must be an array: %w", ErrInvalidDocument)
	}

	if len(pool.MigrationCIDRs) == 0 {
		return nil, fmt.Errorf("v3 pool migration_cidrs must not be empty: %w", ErrInvalidDocument)
	}

	return encode(poolV3{
		SchemaVersion:  pool.SchemaVersion,
		Kind:           pool.Kind,
		PoolID:         pool.PoolID,
		Incarnation:    pool.Incarnation,
		Family:         pool.Family,
		Parent:         pool.Parent,
		Description:    pool.Description,
		Labels:         normalizedLabels(pool.Labels),
		Strategy:       pool.Strategy,
		MigrationCIDRs: append([]string(nil), pool.MigrationCIDRs...),
	})
}

// DecodePoolV3 parses a strict version 3 pool marker and checks its storage key.
func DecodePoolV3(data []byte, expectedPoolID string) (Pool, error) {
	version, keys, err := decodeEnvelope(data, expectedPoolID, poolKind)
	if err != nil {
		return Pool{}, err
	}

	if version != SchemaVersionV3 {
		return Pool{}, fmt.Errorf("schema_version %d: %w", version, ErrUnsupportedSchema)
	}

	if err := requireKeys(keys,
		"schema_version", "kind", "pool_id", "incarnation", "family", "parent",
		"description", "labels", "strategy", "migration_cidrs",
	); err != nil {
		return Pool{}, err
	}

	if err := rejectDuplicateKeys(data); err != nil {
		return Pool{}, err
	}

	var wire poolV3
	if err := json.Unmarshal(data, &wire); err != nil {
		return Pool{}, fmt.Errorf("decode pool v3: %w: %w", err, ErrInvalidDocument)
	}

	if wire.Strategy == "" {
		return Pool{}, fmt.Errorf("v3 pool strategy is required: %w", ErrInvalidDocument)
	}

	if len(wire.MigrationCIDRs) == 0 {
		return Pool{}, fmt.Errorf("v3 pool migration_cidrs must be a non-empty array: %w", ErrInvalidDocument)
	}

	if wire.Labels == nil {
		return Pool{}, fmt.Errorf("v3 pool labels must be an object: %w", ErrInvalidDocument)
	}

	return Pool{
		SchemaVersion:  wire.SchemaVersion,
		Kind:           wire.Kind,
		PoolID:         wire.PoolID,
		Incarnation:    wire.Incarnation,
		Family:         wire.Family,
		Parent:         wire.Parent,
		Description:    wire.Description,
		Labels:         wire.Labels,
		Strategy:       wire.Strategy,
		MigrationCIDRs: append([]string(nil), wire.MigrationCIDRs...),
	}, nil
}

// EncodeAllocationsV4 serializes one strict version 4 allocation-state document.
func EncodeAllocationsV4(allocations Allocations) ([]byte, error) {
	if allocations.SchemaVersion != SchemaVersionV4 {
		return nil, fmt.Errorf("schema_version %d: %w", allocations.SchemaVersion, ErrUnsupportedSchema)
	}

	if err := validateEnvelope(
		allocations.SchemaVersion, allocations.Kind, allocations.PoolID,
		allocationsKind, allocations.PoolID,
	); err != nil {
		return nil, err
	}

	if len(allocations.Ranges) == 0 {
		return nil, fmt.Errorf("v4 allocations ranges must be a non-empty object: %w", ErrInvalidDocument)
	}

	if !validRangeRevision(allocations.RangeRevision) {
		return nil, fmt.Errorf("v4 allocations range_revision is invalid: %w", ErrInvalidDocument)
	}

	if allocations.Allocations == nil {
		return nil, fmt.Errorf("v4 allocations allocations must be an object: %w", ErrInvalidDocument)
	}

	if allocations.Released == nil {
		return nil, fmt.Errorf("v4 allocations released must be an object: %w", ErrInvalidDocument)
	}

	return encode(allocationsV4{
		SchemaVersion: allocations.SchemaVersion,
		Kind:          allocations.Kind,
		PoolID:        allocations.PoolID,
		Incarnation:   allocations.Incarnation,
		Ranges:        allocations.Ranges,
		RangeRevision: allocations.RangeRevision,
		Allocations:   normalizedAllocationLabels(allocations.Allocations),
		Cooldown:      allocations.Cooldown,
		Released:      allocations.Released,
	})
}

// DecodeAllocationsV4 parses one strict version 4 allocation-state document and
// checks its storage key.
func DecodeAllocationsV4(data []byte, expectedPoolID string) (Allocations, error) {
	version, keys, err := decodeEnvelope(data, expectedPoolID, allocationsKind)
	if err != nil {
		return Allocations{}, err
	}

	if version != SchemaVersionV4 {
		return Allocations{}, fmt.Errorf("schema_version %d: %w", version, ErrUnsupportedSchema)
	}

	if err := requireKeys(keys,
		"schema_version", "kind", "pool_id", "incarnation", "ranges", "range_revision",
		"allocations", "cooldown", "released",
	); err != nil {
		return Allocations{}, err
	}

	if err := rejectDuplicateKeys(data); err != nil {
		return Allocations{}, err
	}

	var wire allocationsV4
	if err := json.Unmarshal(data, &wire); err != nil {
		return Allocations{}, fmt.Errorf("decode allocations v4: %w: %w", err, ErrInvalidDocument)
	}

	if len(wire.Ranges) == 0 {
		return Allocations{}, fmt.Errorf("v4 allocations ranges must be a non-empty object: %w", ErrInvalidDocument)
	}

	if !validRangeRevision(wire.RangeRevision) {
		return Allocations{}, fmt.Errorf("v4 allocations range_revision is invalid: %w", ErrInvalidDocument)
	}

	if wire.Allocations == nil {
		return Allocations{}, fmt.Errorf("v4 allocations allocations must be an object: %w", ErrInvalidDocument)
	}

	if wire.Released == nil {
		return Allocations{}, fmt.Errorf("v4 allocations released must be an object: %w", ErrInvalidDocument)
	}

	ranges, err := decodeRangesV4(keys["ranges"])
	if err != nil {
		return Allocations{}, err
	}

	return Allocations{
		SchemaVersion: wire.SchemaVersion,
		Kind:          wire.Kind,
		PoolID:        wire.PoolID,
		Incarnation:   wire.Incarnation,
		Ranges:        ranges,
		RangeRevision: wire.RangeRevision,
		Allocations:   normalizedAllocationLabels(wire.Allocations),
		Cooldown:      wire.Cooldown,
		Released:      wire.Released,
	}, nil
}

func requireKeys(keys map[string]json.RawMessage, names ...string) error {
	allowed := make(map[string]struct{}, len(names))
	for _, name := range names {
		allowed[name] = struct{}{}

		if _, present := keys[name]; !present {
			return fmt.Errorf("required field %q is missing: %w", name, ErrInvalidDocument)
		}
	}

	for name := range keys {
		if _, present := allowed[name]; !present {
			return fmt.Errorf("unexpected field %q: %w", name, ErrInvalidDocument)
		}
	}

	return nil
}

func rejectDuplicateKeys(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))

	opening, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("decode object: %w: %w", err, ErrInvalidDocument)
	}

	if opening != json.Delim('{') {
		return fmt.Errorf("document must be an object: %w", ErrInvalidDocument)
	}

	seen := make(map[string]struct{})

	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return fmt.Errorf("decode object key: %w: %w", err, ErrInvalidDocument)
		}

		name, ok := token.(string)
		if !ok {
			return fmt.Errorf("object key is not a string: %w", ErrInvalidDocument)
		}

		if _, duplicate := seen[name]; duplicate {
			return fmt.Errorf("duplicate field %q: %w", name, ErrInvalidDocument)
		}

		seen[name] = struct{}{}

		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return fmt.Errorf("decode field %q: %w: %w", name, err, ErrInvalidDocument)
		}
	}

	return nil
}

func decodeRangesV4(data json.RawMessage) (map[string]Range, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))

	opening, err := decoder.Token()
	if err != nil {
		return nil, fmt.Errorf("decode v4 ranges: %w: %w", err, ErrInvalidDocument)
	}

	if opening != json.Delim('{') {
		return nil, fmt.Errorf("v4 allocations ranges must be an object: %w", ErrInvalidDocument)
	}

	ranges := make(map[string]Range)

	for decoder.More() {
		token, tokenErr := decoder.Token()
		if tokenErr != nil {
			return nil, fmt.Errorf("decode v4 range name: %w: %w", tokenErr, ErrInvalidDocument)
		}

		name, ok := token.(string)
		if !ok || name == "" {
			return nil, fmt.Errorf("v4 allocations range name is invalid: %w", ErrInvalidDocument)
		}

		if _, duplicate := ranges[name]; duplicate {
			return nil, fmt.Errorf("v4 allocations range name %q is duplicated: %w", name, ErrInvalidDocument)
		}

		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return nil, fmt.Errorf("decode v4 range %q: %w: %w", name, err, ErrInvalidDocument)
		}

		if err := rejectDuplicateKeys(raw); err != nil {
			return nil, fmt.Errorf("v4 allocation range %q: %w", name, err)
		}

		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
			return nil, fmt.Errorf("v4 allocation range %q must be an object: %w", name, ErrInvalidDocument)
		}

		if err := requireKeys(fields, "cidr"); err != nil {
			return nil, fmt.Errorf("v4 allocation range %q: %w", name, err)
		}

		var entry Range
		if err := json.Unmarshal(raw, &entry); err != nil {
			return nil, fmt.Errorf("decode v4 allocation range %q: %w: %w", name, err, ErrInvalidDocument)
		}

		if entry.CIDR == "" {
			return nil, fmt.Errorf("v4 allocation range %q CIDR is required: %w", name, ErrInvalidDocument)
		}

		ranges[name] = entry
	}

	if len(ranges) == 0 {
		return nil, fmt.Errorf("v4 allocations ranges must be a non-empty object: %w", ErrInvalidDocument)
	}

	return ranges, nil
}

func validRangeRevision(revision string) bool {
	if len(revision) != 32 {
		return false
	}

	for _, character := range revision {
		if (character < '0' || character > '9') && (character < 'a' || character > 'f') {
			return false
		}
	}

	return true
}
