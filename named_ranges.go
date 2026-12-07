// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

type namedRangeChange struct {
	Before NamedRange
	After  NamedRange
}

type namedRangeDiff struct {
	Added   []NamedRange
	Removed []NamedRange
	Changed []namedRangeChange
	Renamed []namedRangeChange
}

func (diff namedRangeDiff) empty() bool {
	return len(diff.Added) == 0 && len(diff.Removed) == 0 &&
		len(diff.Changed) == 0 && len(diff.Renamed) == 0
}

func canonicalNamedRanges(ranges []NamedRange, family int) ([]NamedRange, error) {
	if len(ranges) == 0 {
		return nil, rangeError(RangeReasonInvalidRequest, ErrInvalidArgument)
	}

	named := make([]NamedRange, len(ranges))
	seenNames := make(map[string]struct{}, len(ranges))
	prefixes := make([]netip.Prefix, len(ranges))

	for index, entry := range ranges {
		if validatePoolID(entry.Name) != nil {
			return nil, rangeError(
				RangeReasonInvalidName,
				fmt.Errorf("range name %q: %w", entry.Name, ErrInvalidArgument),
			)
		}

		if _, duplicate := seenNames[entry.Name]; duplicate {
			return nil, rangeError(
				RangeReasonInvalidName,
				fmt.Errorf("range name %q is duplicated: %w", entry.Name, ErrInvalidArgument),
			)
		}

		seenNames[entry.Name] = struct{}{}

		if !entry.Request.CIDR.IsValid() || entry.Request.PrefixLength != 0 {
			return nil, rangeError(
				RangeReasonInvalidRequest,
				fmt.Errorf("range %q must contain exactly one explicit CIDR: %w", entry.Name, ErrInvalidArgument),
			)
		}

		canonical, err := canonicalNetPrefix(entry.Request.CIDR)
		if err != nil {
			return nil, rangeError(RangeReasonInvalidRequest, err)
		}

		named[index] = NamedRange{Name: entry.Name, Request: RangeRequest{CIDR: canonical}}
		prefixes[index] = canonical
	}

	if _, err := validateCanonicalCIDRSet(prefixes, family); err != nil {
		return nil, err
	}

	slices.SortFunc(named, func(left, right NamedRange) int {
		return strings.Compare(left.Name, right.Name)
	})

	return named, nil
}

func namedRangeCIDRs(ranges []NamedRange) []netip.Prefix {
	cidrs := make([]netip.Prefix, len(ranges))
	for index, entry := range ranges {
		cidrs[index] = entry.Request.CIDR
	}

	slices.SortFunc(cidrs, func(left, right netip.Prefix) int {
		if comparison := left.Addr().Compare(right.Addr()); comparison != 0 {
			return comparison
		}

		return left.Bits() - right.Bits()
	})

	return cidrs
}

func diffNamedRanges(current, desired []NamedRange, family int) (namedRangeDiff, error) {
	current, err := canonicalNamedRanges(current, family)
	if err != nil {
		return namedRangeDiff{}, fmt.Errorf("canonicalize current ranges: %w", err)
	}

	desired, err = canonicalNamedRanges(desired, family)
	if err != nil {
		return namedRangeDiff{}, fmt.Errorf("canonicalize desired ranges: %w", err)
	}

	currentByName := make(map[string]NamedRange, len(current))
	desiredByName := make(map[string]NamedRange, len(desired))

	for _, entry := range current {
		currentByName[entry.Name] = entry
	}

	for _, entry := range desired {
		desiredByName[entry.Name] = entry
	}

	var diff namedRangeDiff

	for _, entry := range desired {
		previous, found := currentByName[entry.Name]
		switch {
		case !found:
			diff.Added = append(diff.Added, entry)
		case previous.Request != entry.Request:
			diff.Changed = append(diff.Changed, namedRangeChange{Before: previous, After: entry})
		}
	}

	for _, entry := range current {
		if _, found := desiredByName[entry.Name]; !found {
			diff.Removed = append(diff.Removed, entry)
		}
	}

	for index := 0; index < len(diff.Added); index++ {
		for removedIndex := 0; removedIndex < len(diff.Removed); removedIndex++ {
			if diff.Added[index].Request != diff.Removed[removedIndex].Request {
				continue
			}

			diff.Renamed = append(diff.Renamed, namedRangeChange{
				Before: diff.Removed[removedIndex],
				After:  diff.Added[index],
			})
			diff.Added = slices.Delete(diff.Added, index, index+1)
			diff.Removed = slices.Delete(diff.Removed, removedIndex, removedIndex+1)
			index--

			break
		}
	}

	return diff, nil
}
