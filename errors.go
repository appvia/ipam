// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Stable reason categories returned in OpError for named-range operations.
const (
	RangeReasonInvalidName            = "invalid_range_name"
	RangeReasonInvalidRequest         = "invalid_range_request"
	RangeReasonAddressFamilyMismatch  = "address_family_mismatch"
	RangeReasonOverlap                = "overlap"
	RangeReasonInUse                  = "range_in_use"
	RangeReasonUnsupportedChildUpdate = "unsupported_child_range_update"
)

var (
	// ErrNotFound identifies a missing pool or allocation.
	ErrNotFound = errors.New("ipam: not found")
	// ErrConflict identifies a state or identity conflict.
	ErrConflict = errors.New("ipam: conflict")
	// ErrPoolExhausted identifies a pool without a matching free CIDR.
	ErrPoolExhausted = errors.New("ipam: pool exhausted")
	// ErrInvalidCIDR identifies malformed or inconsistent CIDR data.
	ErrInvalidCIDR = errors.New("ipam: invalid CIDR")
	// ErrInvalidArgument identifies an invalid non-CIDR argument.
	ErrInvalidArgument = errors.New("ipam: invalid argument")
	// ErrUnverifiedBackend identifies a backend outside the verified support boundary.
	// Classification alone never returns it.
	ErrUnverifiedBackend = errors.New("ipam: unverified backend")
	// ErrUnsupportedSchema identifies an unknown on-disk schema version.
	ErrUnsupportedSchema = errors.New("ipam: unsupported schema")
)

func unverifiedBackendError() error {
	return fmt.Errorf("%w: conditional creation, replacement and deletion must be enforced "+
		"(S3: PutObject If-None-Match: * for creation and If-Match: <etag> for replacement; "+
		"DeleteObject If-Match: <etag> for deletion). Enforcement cannot be checked by opening; "+
		"ignoring these conditions risks concurrent corruption. Library consent: WithAllowUnverifiedBackend. "+
		"CLI consent: --allow-unverified-backend or IPAM_ALLOW_UNVERIFIED_BACKEND=true. "+
		"See https://github.com/appvia/ipam#supported-backends", ErrUnverifiedBackend)
}

// OpError adds operation and resource context while preserving error identity.
type OpError struct {
	Op     string
	Pool   string
	ID     string
	Reason string
	Err    error
}

// Error implements error.
func (e *OpError) Error() string {
	if e == nil {
		return "<nil>"
	}

	message := e.Op
	if e.Pool != "" {
		// Pool operations ("create pool") already name the noun.
		if e.Op == "pool" || strings.HasSuffix(e.Op, " pool") {
			message += " " + e.Pool
		} else {
			message += " pool " + e.Pool
		}
	}

	if e.ID != "" {
		message += " allocation " + e.ID
	}

	if e.Reason != "" {
		message += " (" + e.Reason + ")"
	}

	if e.Err != nil {
		message += ": " + e.Err.Error()
	}

	if message == "" {
		return "ipam operation failed"
	}

	return message
}

// Unwrap returns the underlying sentinel or cause.
func (e *OpError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Err
}

func rangeError(reason string, err error) error {
	return &OpError{Op: "validate ranges", Reason: reason, Err: err}
}

// UnsupportedPoolsError reports pools that ListPools skipped because a document
// uses a schema version this client does not support. A non-nil error of this
// type comes with a valid partial result. It unwraps to ErrUnsupportedSchema.
type UnsupportedPoolsError struct {
	PoolIDs []string
}

// Error implements error and lists the skipped pool IDs in sorted order.
func (e *UnsupportedPoolsError) Error() string {
	if e == nil {
		return "<nil>"
	}

	ids := slices.Clone(e.PoolIDs)
	slices.Sort(ids)

	return "ipam: unsupported pools: " + strings.Join(ids, ", ")
}

// Unwrap returns ErrUnsupportedSchema.
func (e *UnsupportedPoolsError) Unwrap() error {
	if e == nil {
		return nil
	}

	return ErrUnsupportedSchema
}
