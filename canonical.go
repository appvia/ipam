// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
)

var poolIDPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// NewAllocationID returns a canonical lowercase UUIDv7 allocation ID.
func NewAllocationID() string {
	return uuid.Must(uuid.NewV7()).String()
}

func canonicalPrefix(raw string) (netip.Prefix, error) {
	if strings.Contains(raw, "%") {
		return netip.Prefix{}, fmt.Errorf("parse prefix %q: zones are not allowed: %w", raw, ErrInvalidCIDR)
	}

	prefix, err := netip.ParsePrefix(raw)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("parse prefix %q: %w", raw, ErrInvalidCIDR)
	}

	return canonicalNetPrefix(prefix)
}

func canonicalNetPrefix(prefix netip.Prefix) (netip.Prefix, error) {
	if !prefix.IsValid() || prefix.Addr().Zone() != "" {
		return netip.Prefix{}, fmt.Errorf("canonicalize prefix %q: %w", prefix, ErrInvalidCIDR)
	}

	if prefix.Addr().Is4In6() {
		if prefix.Bits() < 96 {
			return netip.Prefix{}, fmt.Errorf("mapped prefix %q is shorter than /96: %w", prefix, ErrInvalidCIDR)
		}

		prefix = netip.PrefixFrom(prefix.Addr().Unmap(), prefix.Bits()-96)
	}

	return prefix.Masked(), nil
}

func strictAllocationRequest(spec AllocationSpec) (Request, error) {
	hasCIDR := spec.CIDR.IsValid()
	hasPrefixLength := spec.PrefixLength != 0

	switch {
	case hasCIDR && hasPrefixLength:
		return Request{}, fmt.Errorf("CIDR and prefix length are mutually exclusive: %w", ErrInvalidArgument)
	case !hasCIDR && !hasPrefixLength:
		return Request{}, fmt.Errorf("allocation mode is required: %w", ErrInvalidArgument)
	}

	request, err := canonicalAllocationRequest(spec)
	if err != nil {
		return Request{}, err
	}

	if !hasCIDR {
		return request, nil
	}

	effective := spec.CIDR
	if effective.Addr().Is4In6() {
		effective = netip.PrefixFrom(effective.Addr().Unmap(), effective.Bits()-96)
	}

	if masked := effective.Masked(); effective != masked {
		return Request{}, fmt.Errorf(
			"prefix %q contains host bits; use %q: %w",
			spec.CIDR,
			masked,
			ErrInvalidCIDR,
		)
	}

	return request, nil
}

func canonicalPool(pool Pool) (Pool, error) {
	if err := validatePoolID(pool.ID); err != nil {
		return Pool{}, err
	}

	canonical := pool
	if pool.Ranges != nil {
		ranges, err := canonicalNamedRanges(pool.Ranges, pool.Family)
		if err != nil {
			return Pool{}, fmt.Errorf("pool %q ranges: %w", pool.ID, err)
		}

		canonical.Ranges = ranges
		canonical.CIDRs = namedRangeCIDRs(ranges)
	} else {
		if len(pool.CIDRs) == 0 {
			return Pool{}, fmt.Errorf("pool %q has no CIDRs: %w", pool.ID, ErrInvalidCIDR)
		}

		cidrs, err := canonicalCIDRSet(pool.CIDRs, pool.Family)
		if err != nil {
			return Pool{}, fmt.Errorf("pool %q CIDRs: %w", pool.ID, err)
		}

		canonical.CIDRs = cidrs

		canonical.Ranges = make([]NamedRange, len(cidrs))
		for index, cidr := range cidrs {
			name, err := DefaultRangeName(cidr)
			if err != nil {
				return Pool{}, fmt.Errorf("pool %q default range name for %q: %w", pool.ID, cidr, err)
			}

			canonical.Ranges[index] = NamedRange{
				Name: name, Request: RangeRequest{CIDR: cidr},
			}
		}

		slices.SortFunc(canonical.Ranges, func(left, right NamedRange) int {
			return strings.Compare(left.Name, right.Name)
		})
	}

	canonical.Family = prefixFamily(canonical.CIDRs[0])

	if pool.Parent != nil {
		if err := validatePoolID(pool.Parent.PoolID); err != nil {
			return Pool{}, fmt.Errorf("pool %q parent: %w", pool.ID, err)
		}

		childID, _, ok := parseReservedAllocationID(pool.Parent.AllocationID)
		if !ok || childID != pool.ID {
			return Pool{}, fmt.Errorf("pool %q parent allocation %q: %w", pool.ID, pool.Parent.AllocationID, ErrInvalidArgument)
		}

		parent := *pool.Parent
		canonical.Parent = &parent
	}

	canonical.Labels = cloneLabels(pool.Labels)

	return canonical, nil
}

// DefaultRangeName derives the stable name for a canonical CIDR. It is based
// only on the CIDR address bytes and prefix length.
func DefaultRangeName(cidr netip.Prefix) (string, error) {
	canonical, err := canonicalNetPrefix(cidr)
	if err != nil {
		return "", fmt.Errorf("default range name: %w", err)
	}

	if canonical.Addr().Is4() {
		address := canonical.Addr().As4()

		return fmt.Sprintf("cidr-v4-%x-%02x", address, canonical.Bits()), nil
	}

	address := canonical.Addr().As16()

	return fmt.Sprintf("cidr-v6-%x-%02x", address, canonical.Bits()), nil
}

func canonicalCIDRSet(prefixes []netip.Prefix, expectedFamily int) ([]netip.Prefix, error) {
	canonical := make([]netip.Prefix, len(prefixes))
	for index, prefix := range prefixes {
		parsed, err := canonicalNetPrefix(prefix)
		if err != nil {
			return nil, rangeError(RangeReasonInvalidRequest, err)
		}

		if expectedFamily != 0 && prefixFamily(parsed) != expectedFamily {
			return nil, rangeError(
				RangeReasonAddressFamilyMismatch,
				fmt.Errorf("prefix %q does not match family %d: %w", parsed, expectedFamily, ErrInvalidCIDR),
			)
		}

		canonical[index] = parsed
	}

	return validateCanonicalCIDRSet(canonical, expectedFamily)
}

func validateCanonicalCIDRSet(canonical []netip.Prefix, expectedFamily int) ([]netip.Prefix, error) {
	family := expectedFamily
	if family == 0 && len(canonical) != 0 {
		family = prefixFamily(canonical[0])
	}

	slices.SortFunc(canonical, func(left, right netip.Prefix) int {
		if comparison := left.Addr().Compare(right.Addr()); comparison != 0 {
			return comparison
		}

		return left.Bits() - right.Bits()
	})

	for index, prefix := range canonical {
		if family != 0 && prefixFamily(prefix) != family {
			return nil, rangeError(
				RangeReasonAddressFamilyMismatch,
				fmt.Errorf("prefix %q does not match family %d: %w", prefix, family, ErrInvalidCIDR),
			)
		}

		if index != 0 && canonical[index-1].Overlaps(prefix) {
			return nil, rangeError(
				RangeReasonOverlap,
				fmt.Errorf("prefixes %q and %q overlap: %w", canonical[index-1], prefix, ErrInvalidCIDR),
			)
		}
	}

	return canonical, nil
}

func validatePoolID(id string) error {
	if !poolIDPattern.MatchString(id) {
		return fmt.Errorf("pool ID %q: %w", id, ErrInvalidArgument)
	}

	return nil
}

func validateAllocationID(id string) error {
	if _, _, found := parseReservedAllocationID(id); found {
		return nil
	}

	if strings.HasPrefix(id, "pool:") {
		return fmt.Errorf("allocation ID %q: %w", id, ErrInvalidArgument)
	}

	parsed, err := uuid.Parse(id)
	if err != nil || parsed.String() != id {
		return fmt.Errorf("allocation ID %q: %w", id, ErrInvalidArgument)
	}

	return nil
}

func parseReservedAllocationID(id string) (childID, incarnation string, ok bool) {
	parts := strings.Split(id, ":")
	if len(parts) != 3 || parts[0] != "pool" ||
		validatePoolID(parts[1]) != nil || !validIncarnation(parts[2]) {
		return "", "", false
	}

	return parts[1], parts[2], true
}

func newIncarnation() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", fmt.Errorf("generate incarnation: %w", err)
	}

	return hex.EncodeToString(value[:]), nil
}

func prefixFamily(prefix netip.Prefix) int {
	if prefix.Addr().Is4() {
		return 4
	}

	return 6
}

func cloneLabels(labels map[string]string) map[string]string {
	if labels == nil {
		return map[string]string{}
	}

	cloned := make(map[string]string, len(labels))
	for key, value := range labels {
		cloned[key] = value
	}

	return cloned
}
