// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/appvia/ipam/internal/document"
)

func encodePoolDocument(stored poolDocument) ([]byte, error) {
	pool, err := canonicalPool(stored.Pool)
	if err != nil {
		return nil, fmt.Errorf("encode pool document: %w", err)
	}

	if !validIncarnation(stored.Incarnation) {
		return nil, fmt.Errorf("encode pool document incarnation: %w", ErrInvalidArgument)
	}

	cidrs := make([]string, len(pool.CIDRs))
	for index, prefix := range pool.CIDRs {
		cidrs[index] = prefix.String()
	}

	var parent *document.Parent
	if pool.Parent != nil {
		parent = &document.Parent{
			PoolID:       pool.Parent.PoolID,
			AllocationID: pool.Parent.AllocationID,
		}
	}

	if stored.SchemaVersion == document.SchemaVersionV3 {
		migrationCIDRs := make([]string, len(stored.MigrationCIDRs))
		for index, prefix := range stored.MigrationCIDRs {
			canonical, canonicalErr := canonicalNetPrefix(prefix)
			if canonicalErr != nil || canonical != prefix {
				return nil, fmt.Errorf("encode pool document migration CIDR: %w", ErrInvalidCIDR)
			}

			migrationCIDRs[index] = canonical.String()
		}

		if len(migrationCIDRs) == 0 {
			return nil, fmt.Errorf("encode pool document migration CIDRs: %w", ErrInvalidArgument)
		}

		data, encodeErr := document.EncodePoolV3(document.Pool{
			SchemaVersion:  document.SchemaVersionV3,
			Kind:           "pool",
			PoolID:         pool.ID,
			Incarnation:    stored.Incarnation,
			Family:         pool.Family,
			Parent:         parent,
			Description:    pool.Description,
			Labels:         cloneLabels(pool.Labels),
			Strategy:       string(pool.Policy.Strategy),
			MigrationCIDRs: migrationCIDRs,
		})
		if encodeErr != nil {
			return nil, mapDocumentError("encode pool document", encodeErr)
		}

		return data, nil
	}

	if stored.SchemaVersion != 0 && stored.SchemaVersion != document.SchemaVersionV1 &&
		stored.SchemaVersion != document.SchemaVersionV2 {
		return nil, fmt.Errorf("encode pool document schema_version %d: %w", stored.SchemaVersion, ErrUnsupportedSchema)
	}

	// The pool document is v1 exactly when the strategy is lowest, so pools
	// with the pre-policy behaviour keep their v1 bytes.
	schemaVersion, strategy := document.SchemaVersionV1, ""

	switch pool.Policy.Strategy {
	case StrategyLowest:
	case StrategyBestFit:
		schemaVersion, strategy = document.SchemaVersionV2, string(pool.Policy.Strategy)
	default:
		return nil, fmt.Errorf("encode pool document strategy %q: %w", pool.Policy.Strategy, ErrInvalidArgument)
	}

	data, err := document.EncodePool(document.Pool{
		SchemaVersion: schemaVersion,
		Kind:          "pool",
		PoolID:        pool.ID,
		Incarnation:   stored.Incarnation,
		Family:        pool.Family,
		CIDRs:         cidrs,
		Parent:        parent,
		Description:   pool.Description,
		Labels:        cloneLabels(pool.Labels),
		Strategy:      strategy,
	})
	if err != nil {
		return nil, mapDocumentError("encode pool document", err)
	}

	return data, nil
}

func decodePoolDocument(data []byte, expectedPoolID string) (poolDocument, error) {
	stored, err := document.DecodePool(data, expectedPoolID)
	if err != nil {
		if !errors.Is(err, document.ErrUnsupportedSchema) {
			return poolDocument{}, mapDocumentError("decode pool document", err)
		}

		var header struct {
			SchemaVersion *int `json:"schema_version"`
		}
		if jsonErr := json.Unmarshal(data, &header); jsonErr != nil {
			return poolDocument{}, mapDocumentError("decode pool document", err)
		}

		if header.SchemaVersion == nil || *header.SchemaVersion != document.SchemaVersionV3 {
			return poolDocument{}, mapDocumentError("decode pool document", err)
		}

		stored, err = document.DecodePoolV3(data, expectedPoolID)
		if err != nil {
			return poolDocument{}, mapDocumentError("decode pool document", err)
		}
	}

	rawCIDRs := stored.CIDRs
	if stored.SchemaVersion == document.SchemaVersionV3 {
		rawCIDRs = stored.MigrationCIDRs
	}

	cidrs := make([]netip.Prefix, 0, len(rawCIDRs))
	for _, raw := range rawCIDRs {
		prefix, parseErr := canonicalPrefix(raw)
		if parseErr != nil {
			return poolDocument{}, fmt.Errorf("decode pool document CIDR: %w", parseErr)
		}

		cidrs = append(cidrs, prefix)
	}

	strategy := StrategyLowest
	if stored.SchemaVersion != document.SchemaVersionV1 {
		strategy = AllocationStrategy(stored.Strategy)
		if strategy != StrategyLowest && strategy != StrategyBestFit {
			return poolDocument{}, fmt.Errorf("decode pool document strategy %q: %w", stored.Strategy, ErrInvalidArgument)
		}
	}

	pool := Pool{
		ID:          stored.PoolID,
		Family:      stored.Family,
		CIDRs:       cidrs,
		Description: stored.Description,
		Labels:      cloneLabels(stored.Labels),
		Policy:      PoolPolicy{Strategy: strategy},
	}
	if stored.Parent != nil {
		pool.Parent = &ParentRef{
			PoolID:       stored.Parent.PoolID,
			AllocationID: stored.Parent.AllocationID,
		}
	}

	if stored.SchemaVersion == document.SchemaVersionV3 && pool.Parent != nil && len(cidrs) != 1 {
		return poolDocument{}, fmt.Errorf(
			"decode migrated child pool with %d migration CIDRs: %w",
			len(cidrs), ErrInvalidArgument,
		)
	}

	canonical, err := canonicalPool(pool)
	if err != nil {
		return poolDocument{}, fmt.Errorf("decode pool document: %w", err)
	}

	if !validIncarnation(stored.Incarnation) {
		return poolDocument{}, fmt.Errorf("decode pool document incarnation: %w", ErrInvalidArgument)
	}

	if stored.SchemaVersion == document.SchemaVersionV3 {
		canonical.Ranges = nil
		canonical.CIDRs = nil
	}

	return poolDocument{
		Pool:           canonical,
		Incarnation:    stored.Incarnation,
		SchemaVersion:  stored.SchemaVersion,
		MigrationCIDRs: cidrs,
	}, nil
}

func encodeReservationsDocument(stored reservationsDocument) ([]byte, error) {
	if err := validatePoolID(stored.PoolID); err != nil {
		return nil, fmt.Errorf("encode reservations document: %w", err)
	}

	if !validIncarnation(stored.Incarnation) {
		return nil, fmt.Errorf("encode reservations document incarnation: %w", ErrInvalidArgument)
	}

	allocations := make(map[string]document.Allocation, len(stored.Allocations))
	for key, allocation := range stored.Allocations {
		if key != allocation.ID {
			return nil, fmt.Errorf("encode allocation key %q: %w", key, ErrInvalidArgument)
		}

		if err := validateAllocationID(allocation.ID); err != nil {
			return nil, err
		}

		request, err := requestToDocument(allocation.Request)
		if err != nil {
			return nil, fmt.Errorf("encode allocation %q: %w", allocation.ID, err)
		}

		cidr, err := canonicalNetPrefix(allocation.CIDR)
		if err != nil || cidr != allocation.CIDR {
			return nil, fmt.Errorf("encode allocation %q CIDR: %w", allocation.ID, ErrInvalidCIDR)
		}

		allocations[key] = document.Allocation{
			Request:      request,
			CIDR:         cidr.String(),
			Description:  allocation.Description,
			Labels:       cloneLabels(allocation.Labels),
			RequesterRef: allocation.RequesterRef,
			CreatedAt:    allocation.CreatedAt,
		}
	}

	wire := document.Reservations{
		SchemaVersion: document.SchemaVersionV1,
		Kind:          "reservations",
		PoolID:        stored.PoolID,
		Incarnation:   stored.Incarnation,
		Allocations:   allocations,
	}

	// The reservations document is v1 exactly when there is no cooldown and no
	// release record, so pools with the pre-policy behaviour keep their v1 bytes.
	if stored.Cooldown.Mode != CooldownNone || len(stored.Released) != 0 {
		if err := encodeCooldownState(&wire, stored); err != nil {
			return nil, err
		}
	}

	data, err := document.EncodeReservations(wire)
	if err != nil {
		return nil, mapDocumentError("encode reservations document", err)
	}

	return data, nil
}

func encodeAllocationsDocument(stored reservationsDocument) ([]byte, error) {
	if stored.SchemaVersion == document.SchemaVersionV4 || stored.Ranges != nil {
		return encodeAllocationsV4Document(stored)
	}

	legacy, err := encodeReservationsDocument(stored)
	if err != nil {
		return nil, err
	}

	wire, err := document.DecodeReservations(legacy, stored.PoolID)
	if err != nil {
		return nil, mapDocumentError("encode allocations document", err)
	}

	released := wire.Released
	if released == nil {
		released = map[string]string{}
	}

	data, err := document.EncodeAllocations(document.Allocations{
		SchemaVersion: document.SchemaVersionV3,
		Kind:          "allocations",
		PoolID:        wire.PoolID,
		Incarnation:   wire.Incarnation,
		Allocations:   wire.Allocations,
		Cooldown:      wire.Cooldown,
		Released:      released,
	})
	if err != nil {
		return nil, mapDocumentError("encode allocations document", err)
	}

	return data, nil
}

func decodeReservationsDocument(data []byte, expectedPoolID string) (reservationsDocument, error) {
	stored, err := document.DecodeReservations(data, expectedPoolID)
	if err != nil {
		return reservationsDocument{}, mapDocumentError("decode reservations document", err)
	}

	return decodeAllocationDocumentState(stored, "decode reservations document")
}

func decodeAllocationsDocument(data []byte, expectedPoolID string) (reservationsDocument, error) {
	wire, err := document.DecodeAllocations(data, expectedPoolID)
	if err != nil {
		if !errors.Is(err, document.ErrUnsupportedSchema) {
			return reservationsDocument{}, mapDocumentError("decode allocations document", err)
		}

		wire, err = document.DecodeAllocationsV4(data, expectedPoolID)
		if err != nil {
			return reservationsDocument{}, mapDocumentError("decode allocations document", err)
		}
	}

	ranges, err := namedRangesFromDocument(wire.Ranges)
	if err != nil {
		return reservationsDocument{}, fmt.Errorf("decode allocations document ranges: %w", err)
	}

	state, err := decodeAllocationDocumentState(document.Reservations(wire), "decode allocations document")
	if err != nil {
		return reservationsDocument{}, err
	}

	state.SchemaVersion = wire.SchemaVersion
	state.Ranges = ranges
	state.RangeRevision = wire.RangeRevision

	return state, nil
}

func encodeAllocationStateDocument(stored reservationsDocument, migrated bool) ([]byte, error) {
	if migrated {
		return encodeAllocationsDocument(stored)
	}

	return encodeReservationsDocument(stored)
}

func decodeAllocationStateDocument(data []byte, expectedPoolID string, migrated bool) (reservationsDocument, error) {
	if migrated {
		return decodeAllocationsDocument(data, expectedPoolID)
	}

	return decodeReservationsDocument(data, expectedPoolID)
}

func decodeAllocationDocumentState(
	stored document.Reservations,
	operation string,
) (reservationsDocument, error) {
	if err := validatePoolID(stored.PoolID); err != nil {
		return reservationsDocument{}, fmt.Errorf("%s: %w", operation, err)
	}

	if !validIncarnation(stored.Incarnation) {
		return reservationsDocument{}, fmt.Errorf("%s incarnation: %w", operation, ErrInvalidArgument)
	}

	allocations := make(map[string]Allocation, len(stored.Allocations))
	for id, storedAllocation := range stored.Allocations {
		if err := validateAllocationID(id); err != nil {
			return reservationsDocument{}, err
		}

		cidr, err := canonicalPrefix(storedAllocation.CIDR)
		if err != nil || cidr.String() != storedAllocation.CIDR {
			return reservationsDocument{}, fmt.Errorf("decode allocation %q CIDR: %w", id, ErrInvalidCIDR)
		}

		request, err := requestFromDocument(storedAllocation.Request)
		if err != nil {
			return reservationsDocument{}, fmt.Errorf("decode allocation %q request: %w", id, err)
		}

		allocations[id] = Allocation{
			ID:           id,
			PoolID:       stored.PoolID,
			Request:      request,
			CIDR:         cidr,
			Description:  storedAllocation.Description,
			Labels:       cloneLabels(storedAllocation.Labels),
			RequesterRef: storedAllocation.RequesterRef,
			CreatedAt:    storedAllocation.CreatedAt,
		}
	}

	cooldown, released, err := decodeCooldownState(stored)
	if err != nil {
		return reservationsDocument{}, err
	}

	return reservationsDocument{
		PoolID:        stored.PoolID,
		Incarnation:   stored.Incarnation,
		SchemaVersion: stored.SchemaVersion,
		Allocations:   allocations,
		Cooldown:      cooldown,
		Released:      released,
	}, nil
}

// encodeCooldownState fills the v2 cooldown and release records of wire.
func encodeCooldownState(wire *document.Reservations, stored reservationsDocument) error {
	if err := validateCooldown(stored.Cooldown); err != nil {
		return fmt.Errorf("encode reservations document: %w", err)
	}

	wire.SchemaVersion = document.SchemaVersionV2
	if stored.Cooldown.Mode != CooldownNone {
		wire.Cooldown = &document.Cooldown{
			Mode:    string(stored.Cooldown.Mode),
			Seconds: int64(stored.Cooldown.Duration / time.Second),
		}
	}

	wire.Released = make(map[string]string, len(stored.Released))
	for prefix, expiry := range stored.Released {
		cidr, err := canonicalNetPrefix(prefix)
		if err != nil || cidr != prefix {
			return fmt.Errorf("encode release record CIDR: %w", ErrInvalidArgument)
		}

		if expiry.IsZero() {
			return fmt.Errorf("encode release record %q expiry: %w", cidr, ErrInvalidArgument)
		}

		wire.Released[cidr.String()] = expiry.UTC().Format(time.RFC3339Nano)
	}

	return nil
}

// decodeCooldownState validates and converts the v2 cooldown and release
// records; a v1 document has neither.
func decodeCooldownState(stored document.Reservations) (Cooldown, map[netip.Prefix]time.Time, error) {
	var cooldown Cooldown

	if stored.Cooldown != nil {
		if stored.Cooldown.Seconds < int64(minCooldown/time.Second) ||
			stored.Cooldown.Seconds > int64(maxCooldown/time.Second) {
			return Cooldown{}, nil, fmt.Errorf(
				"decode reservations document cooldown seconds must be between 1 and %d: %w",
				int64(maxCooldown/time.Second), ErrInvalidArgument,
			)
		}

		cooldown = Cooldown{
			Mode:     CooldownMode(stored.Cooldown.Mode),
			Duration: time.Duration(stored.Cooldown.Seconds) * time.Second,
		}
		if cooldown.Mode == CooldownNone {
			return Cooldown{}, nil, fmt.Errorf("decode reservations document cooldown mode is empty: %w", ErrInvalidArgument)
		}

		if err := validateCooldown(cooldown); err != nil {
			return Cooldown{}, nil, fmt.Errorf("decode reservations document: %w", err)
		}
	}

	if len(stored.Released) == 0 {
		return cooldown, nil, nil
	}

	released := make(map[netip.Prefix]time.Time, len(stored.Released))
	for raw, rawExpiry := range stored.Released {
		cidr, err := canonicalPrefix(raw)
		if err != nil || cidr.String() != raw {
			return Cooldown{}, nil, fmt.Errorf("decode release record CIDR is not canonical: %w", ErrInvalidArgument)
		}

		expiry, err := time.Parse(time.RFC3339Nano, rawExpiry)
		if err != nil {
			return Cooldown{}, nil, fmt.Errorf("decode release record %q expiry: %w", raw, ErrInvalidArgument)
		}

		if expiry.IsZero() {
			return Cooldown{}, nil, fmt.Errorf("decode release record %q expiry: %w", raw, ErrInvalidArgument)
		}

		released[cidr] = expiry.UTC()
	}

	return cooldown, released, nil
}

func requestToDocument(request Request) (document.Request, error) {
	switch request.Kind {
	case RequestNext:
		if request.PrefixLength < 0 || request.PrefixLength > 128 || request.CIDR.IsValid() {
			return document.Request{}, fmt.Errorf("invalid next request: %w", ErrInvalidArgument)
		}

		return document.Request{Kind: string(RequestNext), PrefixLength: request.PrefixLength}, nil
	case RequestExplicit:
		cidr, err := canonicalNetPrefix(request.CIDR)
		if err != nil || cidr != request.CIDR || request.PrefixLength != 0 {
			return document.Request{}, fmt.Errorf("invalid explicit request: %w", ErrInvalidCIDR)
		}

		return document.Request{Kind: string(RequestExplicit), CIDR: cidr.String()}, nil
	default:
		return document.Request{}, fmt.Errorf("request kind %q: %w", request.Kind, ErrInvalidArgument)
	}
}

func requestFromDocument(stored document.Request) (Request, error) {
	switch RequestKind(stored.Kind) {
	case RequestNext:
		if stored.PrefixLength < 0 || stored.PrefixLength > 128 || stored.CIDR != "" {
			return Request{}, fmt.Errorf("invalid next request: %w", ErrInvalidArgument)
		}

		return Request{Kind: RequestNext, PrefixLength: stored.PrefixLength}, nil
	case RequestExplicit:
		cidr, err := canonicalPrefix(stored.CIDR)
		if err != nil || cidr.String() != stored.CIDR || stored.PrefixLength != 0 {
			return Request{}, fmt.Errorf("invalid explicit request: %w", ErrInvalidCIDR)
		}

		return Request{Kind: RequestExplicit, CIDR: cidr}, nil
	default:
		return Request{}, fmt.Errorf("request kind %q: %w", stored.Kind, ErrInvalidArgument)
	}
}

func mapDocumentError(operation string, err error) error {
	switch {
	case errors.Is(err, document.ErrUnsupportedSchema):
		return fmt.Errorf("%s: %w", operation, ErrUnsupportedSchema)
	case errors.Is(err, document.ErrInvalidDocument):
		return fmt.Errorf("%s: %w", operation, ErrInvalidArgument)
	default:
		return fmt.Errorf("%s: %w", operation, err)
	}
}
