// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	mathrand "math/rand"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/appvia/ipam/storage"
	"github.com/appvia/ipam/storage/memory"
)

const (
	testAllocationID  = "01900000-0000-7000-8000-000000000001"
	testAllocationID2 = "01900000-0000-7000-8000-000000000002"
)

var testIncarnationSeed atomic.Uint32

func TestClientPoolAndAllocationAPI(t *testing.T) {
	t.Parallel()

	client := newTestClient(memory.New())
	ctx := t.Context()
	spec := PoolSpec{
		ID:          "prod",
		CIDRs:       []netip.Prefix{netip.MustParsePrefix("10.0.0.5/16")},
		Description: "production",
		Labels:      map[string]string{"env": "prod"},
	}

	created, err := client.CreatePool(ctx, spec)
	assertNoError(t, err)

	if created.CIDRs[0] != netip.MustParsePrefix("10.0.0.0/16") {
		t.Fatalf("CreatePool() CIDRs = %v", created.CIDRs)
	}

	got, err := client.GetPool(ctx, "prod")
	assertNoError(t, err)

	if got.ID != created.ID || got.Description != "production" {
		t.Fatalf("GetPool() = %#v", got)
	}

	pools, err := client.ListPools(ctx)
	assertNoError(t, err)

	if len(pools) != 1 || pools[0].ID != "prod" {
		t.Fatalf("ListPools() = %#v", pools)
	}

	allocation, err := client.Allocate(ctx, "prod", AllocationSpec{
		ID:           testAllocationID,
		PrefixLength: 24,
		Description:  "network",
		Labels:       map[string]string{"team": "platform"},
	})
	assertNoError(t, err)

	gotAllocation, err := client.GetAllocation(ctx, "prod", testAllocationID)
	assertNoError(t, err)

	if !allocationsEqual(gotAllocation, allocation) {
		t.Fatalf("GetAllocation() = %#v, want %#v", gotAllocation, allocation)
	}

	allocations, err := client.ListAllocations(ctx, "prod")
	assertNoError(t, err)

	if len(allocations) != 1 || !allocationsEqual(allocations[0], allocation) {
		t.Fatalf("ListAllocations() = %#v", allocations)
	}

	assertNoError(t, client.UpdatePoolMetadata(ctx, "prod", "updated", map[string]string{"x": "y"}))
	updatedPool, err := client.GetPool(ctx, "prod")
	assertNoError(t, err)

	if updatedPool.Description != "updated" || updatedPool.Labels["x"] != "y" {
		t.Fatalf("updated pool = %#v", updatedPool)
	}

	assertNoError(t, client.UpdateAllocationMetadata(ctx, "prod", testAllocationID, "updated", map[string]string{"a": "b"}))
	updatedAllocation, err := client.GetAllocation(ctx, "prod", testAllocationID)
	assertNoError(t, err)

	if updatedAllocation.Description != "updated" || updatedAllocation.Labels["a"] != "b" {
		t.Fatalf("updated allocation = %#v", updatedAllocation)
	}

	if updatedAllocation.CIDR != allocation.CIDR || updatedAllocation.ID != allocation.ID ||
		updatedAllocation.Request != allocation.Request || !updatedAllocation.CreatedAt.Equal(allocation.CreatedAt) {
		t.Fatalf("metadata update changed immutable fields: before %#v after %#v", allocation, updatedAllocation)
	}

	assertNoError(t, client.Release(ctx, "prod", testAllocationID))
	assertNoError(t, client.Release(ctx, "prod", testAllocationID))

	if _, err := client.GetAllocation(ctx, "prod", testAllocationID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetAllocation() after release error = %v", err)
	}

	assertNoError(t, client.DeletePool(ctx, "prod"))

	if _, err := client.GetPool(ctx, "prod"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetPool() after delete error = %v", err)
	}
}

// @spec ALLOCATIONS-R010.S1
func TestRequesterReferenceRecordAndRetrieve(t *testing.T) {
	t.Parallel()

	client := newTestClient(memory.New())
	mustCreatePool(t, client, "prod", "10.0.0.0/16")

	created, err := client.Allocate(t.Context(), "prod", AllocationSpec{
		ID:           testAllocationID,
		PrefixLength: 24,
		RequesterRef: "request-258-a",
	})
	assertNoError(t, err)

	if created.RequesterRef != "request-258-a" {
		t.Fatalf("Allocate() requester reference = %q", created.RequesterRef)
	}

	retrieved, err := client.GetAllocation(t.Context(), "prod", testAllocationID)
	assertNoError(t, err)

	if retrieved.RequesterRef != "request-258-a" {
		t.Fatalf("GetAllocation() requester reference = %q", retrieved.RequesterRef)
	}

	allocations, err := client.ListAllocations(t.Context(), "prod")
	assertNoError(t, err)

	if len(allocations) != 1 || allocations[0].RequesterRef != "request-258-a" {
		t.Fatalf("ListAllocations() = %#v", allocations)
	}
}

// @spec ALLOCATIONS-R010.S2
func TestRequesterReferenceExistingAllocationWithoutReference(t *testing.T) {
	t.Parallel()

	client := newTestClient(memory.New())
	mustCreatePool(t, client, "prod", "10.0.0.0/16")

	_, err := client.Allocate(t.Context(), "prod", AllocationSpec{
		ID:           testAllocationID,
		PrefixLength: 24,
	})
	assertNoError(t, err)

	retrieved, err := client.GetAllocation(t.Context(), "prod", testAllocationID)
	assertNoError(t, err)

	if retrieved.RequesterRef != "" {
		t.Fatalf("GetAllocation() requester reference = %q, want empty", retrieved.RequesterRef)
	}

	allocations, err := client.ListAllocations(t.Context(), "prod")
	assertNoError(t, err)

	if len(allocations) != 1 || allocations[0].RequesterRef != "" {
		t.Fatalf("ListAllocations() = %#v", allocations)
	}
}

// @spec ALLOCATIONS-R010.S3
func TestRequesterReferenceIsImmutable(t *testing.T) {
	t.Parallel()

	client := newTestClient(memory.New())
	mustCreatePool(t, client, "prod", "10.0.0.0/16")

	_, err := client.Allocate(t.Context(), "prod", AllocationSpec{
		ID:           testAllocationID,
		PrefixLength: 24,
		RequesterRef: "request-258-a",
	})
	assertNoError(t, err)

	assertNoError(t, client.UpdateAllocationMetadata(
		t.Context(), "prod", testAllocationID, "updated", map[string]string{"state": "updated"},
	))

	replayed, err := client.Allocate(t.Context(), "prod", AllocationSpec{
		ID:           testAllocationID,
		PrefixLength: 24,
		RequesterRef: "request-258-b",
	})
	assertNoError(t, err)

	if replayed.RequesterRef != "request-258-a" {
		t.Fatalf("same-ID replay requester reference = %q", replayed.RequesterRef)
	}

	retrieved, err := client.GetAllocation(t.Context(), "prod", testAllocationID)
	assertNoError(t, err)

	if retrieved.RequesterRef != "request-258-a" {
		t.Fatalf("updated allocation requester reference = %q", retrieved.RequesterRef)
	}
}

func TestAC12AllocationReadersRejectInvalidClients(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		client *Client
	}{
		{name: "nil client", client: nil},
		{name: "no storage", client: New(nil)},
		{name: "negative max attempts", client: New(memory.New(), WithMaxAttempts(-1))},
	}

	for _, test := range tests {
		t.Run(test.name+" GetAllocation", func(t *testing.T) {
			_, err := test.client.GetAllocation(t.Context(), "pool-a", testAllocationID)
			if !errors.Is(err, ErrInvalidArgument) {
				t.Fatalf("GetAllocation() error = %v, want ErrInvalidArgument", err)
			}
		})

		t.Run(test.name+" ListAllocations", func(t *testing.T) {
			_, err := test.client.ListAllocations(t.Context(), "pool-a")
			if !errors.Is(err, ErrInvalidArgument) {
				t.Fatalf("ListAllocations() error = %v, want ErrInvalidArgument", err)
			}
		})
	}
}

func TestAllocateConcurrentGeneratedIDs(t *testing.T) {
	t.Parallel()

	store := memory.New()

	var next atomic.Int64

	client := New(
		store,
		WithClock(func() time.Time { return time.Unix(1, 0).UTC() }),
		WithIDGenerator(func() string {
			n := next.Add(1)
			return fmt.Sprintf("01900000-0000-7000-8000-%012d", n)
		}),
		WithSleeper(noSleep),
	)
	mustCreatePool(t, client, "prod", "10.0.0.0/16")

	results := runConcurrentAllocations(t, 8, func() (Allocation, error) {
		return client.Allocate(t.Context(), "prod", AllocationSpec{PrefixLength: 24})
	})

	cidrs := make([]netip.Prefix, 0, len(results))

	ids := make(map[string]struct{}, len(results))
	for _, result := range results {
		assertNoError(t, result.err)
		cidrs = append(cidrs, result.allocation.CIDR)
		ids[result.allocation.ID] = struct{}{}
	}

	slices.SortFunc(cidrs, func(a, b netip.Prefix) int { return a.Addr().Compare(b.Addr()) })

	for index, cidr := range cidrs {
		want := netip.MustParsePrefix(fmt.Sprintf("10.0.%d.0/24", index))
		if cidr != want {
			t.Fatalf("CIDR %d = %s, want %s", index, cidr, want)
		}
	}

	if len(ids) != 8 {
		t.Fatalf("unique generated IDs = %d, want 8", len(ids))
	}
}

func TestAllocateSameIDConvergesAndReuseConflicts(t *testing.T) {
	t.Parallel()

	store := memory.New()
	clients := []*Client{
		newTestClient(store),
		newTestClient(store),
	}
	mustCreatePool(t, clients[0], "prod", "10.0.0.0/16")

	results := runConcurrentAllocationsIndex(t, 8, func(index int) (Allocation, error) {
		return clients[index%len(clients)].Allocate(t.Context(), "prod", AllocationSpec{
			ID:           testAllocationID,
			PrefixLength: 24,
		})
	})
	for _, result := range results {
		assertNoError(t, result.err)

		if result.allocation.CIDR != netip.MustParsePrefix("10.0.0.0/24") {
			t.Fatalf("Allocate() CIDR = %s", result.allocation.CIDR)
		}
	}

	allocations, err := clients[0].ListAllocations(t.Context(), "prod")
	assertNoError(t, err)

	if len(allocations) != 1 {
		t.Fatalf("ListAllocations() count = %d, want 1", len(allocations))
	}

	_, err = clients[0].Allocate(t.Context(), "prod", AllocationSpec{
		ID:           testAllocationID,
		PrefixLength: 25,
	})
	assertConflictReason(t, err, "id_reused")
}

func TestAllocateAC1AC2AC16AC20RejectsHostBitsBeforeStateAccess(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		poolCIDR   string
		submitted  string
		correction string
	}{
		{
			name: "AC-1 and AC-16 reject IPv4 host bits", poolCIDR: "192.0.2.0/24",
			submitted: "192.0.2.129/24", correction: "192.0.2.0/24",
		},
		{
			name: "AC-2 and AC-16 reject IPv6 host bits", poolCIDR: "2001:db8::/64",
			submitted: "2001:db8::abcd/64", correction: "2001:db8::/64",
		},
		{
			name: "AC-20 rejects mapped IPv4 host bits with native correction", poolCIDR: "192.0.2.0/24",
			submitted: "::ffff:192.0.2.129/120", correction: "192.0.2.0/24",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			base := memory.New()
			mustCreatePool(t, newTestClient(base), "prod", test.poolCIDR)
			store := &recordingStore{Storage: base}

			_, err := newTestClient(store).Allocate(t.Context(), "prod", AllocationSpec{
				ID: testAllocationID, CIDR: netip.MustParsePrefix(test.submitted),
			})
			if !errors.Is(err, ErrInvalidCIDR) {
				t.Fatalf("Allocate() error = %v, want ErrInvalidCIDR", err)
			}

			if text := err.Error(); !strings.Contains(text, test.submitted) ||
				strings.Count(text, test.correction) != 1 {
				t.Fatalf("Allocate() error = %q, want submitted prefix and one correction %q", text, test.correction)
			}

			if reads := store.readKeys(); len(reads) != 0 {
				t.Fatalf("Allocate() reads = %v, want none", reads)
			}

			if writes := store.writeKeys(); len(writes) != 0 {
				t.Fatalf("Allocate() writes = %v, want none", writes)
			}
		})
	}
}

func TestAllocateAC3AC17RejectsInvalidSelectorShapeBeforeCIDRValidation(t *testing.T) {
	t.Parallel()

	base := memory.New()
	mustCreatePool(t, newTestClient(base), "prod", "192.0.2.0/24")

	tests := []struct {
		name string
		spec AllocationSpec
		want string
	}{
		{
			name: "AC-3 omitted mode",
			spec: AllocationSpec{ID: testAllocationID},
			want: "allocation mode is required",
		},
		{
			name: "AC-17 both modes suppress CIDR correction",
			spec: AllocationSpec{
				ID: testAllocationID, PrefixLength: 24, CIDR: netip.MustParsePrefix("192.0.2.129/24"),
			},
			want: "mutually exclusive",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &recordingStore{Storage: base}

			_, err := newTestClient(store).Allocate(t.Context(), "prod", test.spec)
			if !errors.Is(err, ErrInvalidArgument) {
				t.Fatalf("Allocate() error = %v, want ErrInvalidArgument", err)
			}

			if text := err.Error(); !strings.Contains(text, test.want) ||
				strings.Contains(text, "192.0.2.0/24") {
				t.Fatalf("Allocate() error = %q, want %q and no CIDR correction", text, test.want)
			}

			if reads := store.readKeys(); len(reads) != 0 {
				t.Fatalf("Allocate() reads = %v, want none", reads)
			}

			if writes := store.writeKeys(); len(writes) != 0 {
				t.Fatalf("Allocate() writes = %v, want none", writes)
			}
		})
	}
}

func TestAllocateTreatsEveryNonzeroPrefixLengthAsSelectedMode(t *testing.T) {
	t.Parallel()

	base := memory.New()
	mustCreatePool(t, newTestClient(base), "prod", "192.0.2.0/24")

	for _, prefixLength := range []int{-1, 129} {
		store := &recordingStore{Storage: base}

		_, err := newTestClient(store).Allocate(t.Context(), "prod", AllocationSpec{
			ID: testAllocationID, PrefixLength: prefixLength,
		})
		if !errors.Is(err, ErrInvalidCIDR) {
			t.Fatalf("Allocate() with prefix length %d error = %v, want ErrInvalidCIDR", prefixLength, err)
		}

		if errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("Allocate() with prefix length %d classified as a missing mode: %v", prefixLength, err)
		}

		if reads := store.readKeys(); len(reads) != 0 {
			t.Fatalf("Allocate() reads = %v, want none", reads)
		}

		if writes := store.writeKeys(); len(writes) != 0 {
			t.Fatalf("Allocate() writes = %v, want none", writes)
		}
	}
}

func TestAllocateSingleMetadataFailureKeepsExistingOpError(t *testing.T) {
	t.Parallel()

	store := &recordingStore{Storage: memory.New()}

	_, err := newTestClient(store).Allocate(t.Context(), "prod", AllocationSpec{
		ID:           testAllocationID,
		PrefixLength: 24,
		Description:  strings.Repeat("x", maxDescriptionBytes+1),
	})
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("Allocate() error = %v, want ErrInvalidArgument", err)
	}

	opErr, ok := err.(*OpError)
	if !ok {
		t.Fatalf("Allocate() error type = %T, want *OpError", err)
	}

	if opErr.Op != "allocate" || opErr.Pool != "prod" || opErr.ID != testAllocationID ||
		opErr.Reason != "invalid_metadata" {
		t.Fatalf("Allocate() error = %#v, want unchanged metadata OpError", opErr)
	}

	if reads := store.readKeys(); len(reads) != 0 {
		t.Fatalf("Allocate() reads = %v, want none", reads)
	}

	if writes := store.writeKeys(); len(writes) != 0 {
		t.Fatalf("Allocate() writes = %v, want none", writes)
	}
}

func TestAllocateAC9SingleMissingModeKeepsExistingOpError(t *testing.T) {
	t.Parallel()

	store := &recordingStore{Storage: memory.New()}

	_, err := newTestClient(store).Allocate(t.Context(), "prod", AllocationSpec{ID: testAllocationID})
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("Allocate() error = %v, want ErrInvalidArgument", err)
	}

	opErr, ok := err.(*OpError)
	if !ok {
		t.Fatalf("Allocate() error type = %T, want *OpError", err)
	}

	if opErr.Op != "allocate" || opErr.Pool != "prod" || opErr.ID != testAllocationID ||
		opErr.Reason != "" || !strings.Contains(opErr.Error(), "allocation mode is required") {
		t.Fatalf("Allocate() error = %#v, want unchanged request OpError", opErr)
	}

	if reads := store.readKeys(); len(reads) != 0 {
		t.Fatalf("Allocate() reads = %v, want none", reads)
	}

	if writes := store.writeKeys(); len(writes) != 0 {
		t.Fatalf("Allocate() writes = %v, want none", writes)
	}
}

func TestAllocateReportsAllIndependentLocalValidationErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		submitted  string
		correction string
	}{
		{
			name:       "AC-1 joins IPv4 host-bit diagnosis",
			submitted:  "192.0.2.129/24",
			correction: "192.0.2.0/24",
		},
		{
			name:       "AC-2 joins IPv6 host-bit diagnosis",
			submitted:  "2001:db8::abcd/64",
			correction: "2001:db8::/64",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &recordingStore{Storage: memory.New()}
			rejectedDescription := strings.Repeat("private-description", 80)
			spec := AllocationSpec{
				ID:          "not-a-uuid",
				CIDR:        netip.MustParsePrefix(test.submitted),
				Description: rejectedDescription,
				Labels:      map[string]string{"private-label": "private-value"},
			}

			_, err := newTestClient(store).Allocate(t.Context(), "Invalid Pool", spec)
			if !errors.Is(err, ErrInvalidArgument) || !errors.Is(err, ErrInvalidCIDR) {
				t.Fatalf("Allocate() error = %v, want both invalid-argument and invalid-CIDR identities", err)
			}

			opErr, ok := err.(*OpError)
			if !ok {
				t.Fatalf("Allocate() error type = %T, want outer *OpError", err)
			}

			if opErr.Op != "allocate" || opErr.Pool != "Invalid Pool" || opErr.ID != spec.ID ||
				opErr.Reason != "invalid_request" {
				t.Fatalf("Allocate() outer error = %#v, want invalid_request context", opErr)
			}

			joined, ok := opErr.Err.(interface{ Unwrap() []error })
			if !ok {
				t.Fatalf("outer cause type = %T, want errors.Join result", opErr.Err)
			}

			causes := joined.Unwrap()
			if len(causes) != 4 {
				t.Fatalf("joined causes = %d, want 4", len(causes))
			}

			wantReasons := []string{"", "", "invalid_metadata", ""}

			for index, cause := range causes {
				causeOpErr, ok := cause.(*OpError)
				if !ok {
					t.Fatalf("cause %d type = %T, want *OpError", index, cause)
				}

				if causeOpErr.Reason != wantReasons[index] {
					t.Fatalf("cause %d reason = %q, want %q", index, causeOpErr.Reason, wantReasons[index])
				}
			}

			text := err.Error()
			markers := []string{
				`pool ID "Invalid Pool"`,
				`allocation ID "not-a-uuid"`,
				"description exceeds 1024 bytes",
				"prefix " + fmt.Sprintf("%q", test.submitted) + " contains host bits; use " +
					fmt.Sprintf("%q", test.correction),
			}

			last := -1

			for _, marker := range markers {
				position := strings.Index(text, marker)
				if position <= last {
					t.Fatalf("error %q does not render cause %q after its predecessor", text, marker)
				}

				last = position
			}

			if strings.Contains(text, rejectedDescription) || strings.Contains(text, "private-label") ||
				strings.Contains(text, "private-value") {
				t.Fatalf("error %q renders rejected metadata", text)
			}

			if strings.Count(text, test.correction) != 1 {
				t.Fatalf("error %q must contain one correction %q", text, test.correction)
			}

			if reads := store.readKeys(); len(reads) != 0 {
				t.Fatalf("Allocate() reads = %v, want none", reads)
			}

			if writes := store.writeKeys(); len(writes) != 0 {
				t.Fatalf("Allocate() writes = %v, want none", writes)
			}
		})
	}
}

func TestAllocateAC3ReportsJoinedMissingModeWithoutStateAccess(t *testing.T) {
	t.Parallel()

	store := &recordingStore{Storage: memory.New()}
	rejectedDescription := strings.Repeat("private-description", 80)

	_, err := newTestClient(store).Allocate(t.Context(), "prod", AllocationSpec{
		ID:          "not-a-uuid",
		Description: rejectedDescription,
	})
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("Allocate() error = %v, want ErrInvalidArgument", err)
	}

	opErr, ok := err.(*OpError)
	if !ok || opErr.Reason != "invalid_request" {
		t.Fatalf("Allocate() error = %#v, want invalid_request OpError", err)
	}

	joined, ok := opErr.Err.(interface{ Unwrap() []error })
	if !ok {
		t.Fatalf("outer cause type = %T, want errors.Join result", opErr.Err)
	}

	causes := joined.Unwrap()
	if len(causes) != 3 {
		t.Fatalf("joined causes = %d, want 3", len(causes))
	}

	last, ok := causes[2].(*OpError)
	if !ok || !strings.Contains(last.Error(), "allocation mode is required") {
		t.Fatalf("last cause = %#v, want missing-mode OpError", causes[2])
	}

	metadata, ok := causes[1].(*OpError)
	if !ok || metadata.Reason != "invalid_metadata" {
		t.Fatalf("metadata cause = %#v, want invalid_metadata OpError", causes[1])
	}

	if text := err.Error(); strings.Contains(text, rejectedDescription) {
		t.Fatalf("error %q renders rejected metadata", text)
	}

	if reads := store.readKeys(); len(reads) != 0 {
		t.Fatalf("Allocate() reads = %v, want none", reads)
	}

	if writes := store.writeKeys(); len(writes) != 0 {
		t.Fatalf("Allocate() writes = %v, want none", writes)
	}
}

func TestAllocateStrictParserPreservesChildPoolCanonicalization(t *testing.T) {
	t.Parallel()

	client := newTestClient(memory.New())
	mustCreatePool(t, client, "parent", "192.0.2.0/24")

	child, err := client.CreatePool(t.Context(), PoolSpec{
		ID:         "child",
		ParentPool: "parent",
		Request: Request{
			Kind: RequestExplicit, CIDR: netip.MustParsePrefix("192.0.2.65/26"),
		},
	})
	assertNoError(t, err)

	want := netip.MustParsePrefix("192.0.2.64/26")
	if len(child.CIDRs) != 1 || child.CIDRs[0] != want {
		t.Fatalf("CreatePool() CIDRs = %v, want %s", child.CIDRs, want)
	}
}

func TestAllocateAC7AC12RejectsInvalidInputWithoutChangingState(t *testing.T) {
	t.Parallel()

	base := memory.New()
	client := newTestClient(base)
	_, err := client.CreatePool(t.Context(), PoolSpec{
		ID:    "prod",
		CIDRs: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")},
		Policy: PoolPolicy{Cooldown: Cooldown{
			Mode: CooldownStrict, Duration: time.Hour,
		}},
	})
	assertNoError(t, err)

	existing, err := client.Allocate(t.Context(), "prod", AllocationSpec{
		ID: testAllocationID, CIDR: netip.MustParsePrefix("192.0.2.0/25"),
	})
	assertNoError(t, err)
	_, err = client.Allocate(t.Context(), "prod", AllocationSpec{
		ID: testAllocationID2, CIDR: netip.MustParsePrefix("192.0.2.128/25"),
	})
	assertNoError(t, err)
	assertNoError(t, client.Release(t.Context(), "prod", testAllocationID2))

	before, _, err := base.Get(t.Context(), reservationsKey("prod"))
	assertNoError(t, err)

	store := &recordingStore{Storage: base}

	for _, test := range []struct {
		spec    AllocationSpec
		wantErr error
	}{
		{
			spec: AllocationSpec{
				ID: testAllocationID, CIDR: netip.MustParsePrefix("192.0.2.1/25"),
			},
			wantErr: ErrInvalidCIDR,
		},
		{
			spec: AllocationSpec{ID: testAllocationID}, wantErr: ErrInvalidArgument,
		},
		{
			spec: AllocationSpec{
				ID:          "not-a-uuid",
				CIDR:        netip.MustParsePrefix("192.0.2.1/25"),
				Description: strings.Repeat("private-description", 80),
			},
			wantErr: ErrInvalidCIDR,
		},
	} {
		_, err = newTestClient(store).Allocate(t.Context(), "prod", test.spec)
		if !errors.Is(err, test.wantErr) {
			t.Fatalf("Allocate() error = %v, want %v", err, test.wantErr)
		}
	}

	if reads := store.readKeys(); len(reads) != 0 {
		t.Fatalf("Allocate() reads = %v, want none", reads)
	}

	if writes := store.writeKeys(); len(writes) != 0 {
		t.Fatalf("Allocate() writes = %v, want none", writes)
	}

	after, _, err := base.Get(t.Context(), reservationsKey("prod"))
	assertNoError(t, err)

	if !bytes.Equal(after, before) {
		t.Fatal("allocation and release state changed after rejected requests")
	}

	got, err := client.GetAllocation(t.Context(), "prod", testAllocationID)
	assertNoError(t, err)

	if !allocationsEqual(got, existing) {
		t.Fatalf("existing allocation = %#v, want %#v", got, existing)
	}
}

func TestCreatePoolConcurrentSameAndDifferentSpecs(t *testing.T) {
	t.Parallel()

	newRacingClients := func(store storage.Storage) ([]*Client, []*committedWriteStore) {
		clients := make([]*Client, 8)
		recorders := make([]*committedWriteStore, 8)

		for index := range clients {
			recorders[index] = &committedWriteStore{Storage: store}
			clients[index] = New(
				recorders[index],
				WithRand(mathrand.New(mathrand.NewSource(int64(index)+1))),
				WithSleeper(yieldSleeper),
				WithMaxAttempts(0),
			)
		}

		return clients, recorders
	}

	t.Run("same spec converges", func(t *testing.T) {
		store := memory.New()
		clients, _ := newRacingClients(store)

		results := runConcurrentPools(t, clients, func(index int) PoolSpec {
			return PoolSpec{ID: "prod", CIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/16")}}
		})

		var first Pool

		for index, result := range results {
			assertNoError(t, result.err)

			if index == 0 {
				first = result.pool
			}

			if !poolsEqual(result.pool, first) || result.pool.CIDRs[0] != netip.MustParsePrefix("10.0.0.0/16") {
				t.Fatalf("CreatePool() = %#v, want %#v", result.pool, first)
			}
		}

		if _, err := newTestClient(store).Allocate(t.Context(), "prod", AllocationSpec{PrefixLength: 24}); err != nil {
			t.Fatalf("Allocate() after same-spec race = %v", err)
		}
	})

	t.Run("different specs have one winner", func(t *testing.T) {
		store := memory.New()
		clients, recorders := newRacingClients(store)

		results := runConcurrentPools(t, clients, func(index int) PoolSpec {
			return PoolSpec{
				ID:    "prod",
				CIDRs: []netip.Prefix{netip.MustParsePrefix(fmt.Sprintf("10.%d.0.0/16", index))},
			}
		})
		successes := 0

		for index, result := range results {
			switch {
			case result.err == nil:
				successes++
			case conflictReason(result.err, "pool_exists"):
				if writes := recorders[index].committedKeys(); len(writes) != 0 {
					t.Fatalf("losing creator %d committed writes %v", index, writes)
				}
			default:
				t.Fatalf("CreatePool() unexpected error = %v", result.err)
			}
		}

		if successes != 1 {
			t.Fatalf("successes = %d, want 1", successes)
		}

		if _, err := newTestClient(store).Allocate(t.Context(), "prod", AllocationSpec{PrefixLength: 24}); err != nil {
			t.Fatalf("winner pool not allocatable: %v", err)
		}
	})
}

func TestCreatePoolAC3DifferentSpecsLosingCreatorWritesNothing(t *testing.T) {
	base := memory.New()
	ready := []chan struct{}{make(chan struct{}), make(chan struct{})}
	resume := make(chan struct{})
	recorders := make([]*committedWriteStore, 2)
	clients := make([]*Client, 2)

	for index := range clients {
		recorders[index] = &committedWriteStore{Storage: base}
		clients[index] = New(
			&createReadBarrierStore{
				Storage: recorders[index],
				key:     allocationsKey("prod"),
				ready:   ready[index],
				resume:  resume,
			},
			WithRand(mathrand.New(mathrand.NewSource(int64(index)+1))),
			WithSleeper(yieldSleeper),
			WithMaxAttempts(0),
		)
	}

	results := make([]poolResult, len(clients))

	var wait sync.WaitGroup
	for index, client := range clients {
		wait.Add(1)

		go func() {
			defer wait.Done()

			results[index].pool, results[index].err = client.CreatePool(t.Context(), PoolSpec{
				ID:    "prod",
				CIDRs: []netip.Prefix{netip.MustParsePrefix(fmt.Sprintf("10.%d.0.0/16", index))},
			})
		}()
	}

	for _, reached := range ready {
		<-reached
	}

	close(resume)
	wait.Wait()

	successes := 0

	for index, result := range results {
		if result.err == nil {
			successes++

			continue
		}

		if !conflictReason(result.err, "pool_exists") {
			t.Fatalf("losing creator %d error = %v, want pool_exists", index, result.err)
		}

		if writes := recorders[index].committedKeys(); len(writes) != 0 {
			t.Fatalf("losing creator %d committed writes %v", index, writes)
		}
	}

	if successes != 1 {
		t.Fatalf("successful creators = %d, want 1", successes)
	}
}

type createReadBarrierStore struct {
	storage.Storage
	key    string
	ready  chan struct{}
	resume chan struct{}
	once   sync.Once
}

func (store *createReadBarrierStore) Get(
	ctx context.Context,
	key string,
) ([]byte, storage.Version, error) {
	data, version, err := store.Storage.Get(ctx, key)
	if key == store.key {
		store.once.Do(func() {
			close(store.ready)

			select {
			case <-store.resume:
			case <-ctx.Done():
			}
		})
	}

	return data, version, err
}

func TestAllocatePermanentPreconditionUsesExactlyMaxAttempts(t *testing.T) {
	t.Parallel()

	base := memory.New()
	client := New(base, WithSleeper(noSleep))
	mustCreatePool(t, client, "prod", "10.0.0.0/16")

	store := &permanentPreconditionStore{Storage: base}

	_, err := New(store, WithMaxAttempts(8), WithSleeper(noSleep)).Allocate(
		t.Context(),
		"prod",
		AllocationSpec{ID: testAllocationID, PrefixLength: 24},
	)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Allocate() error = %v, want ErrConflict", err)
	}

	assertConflictReason(t, err, "contention")

	if got := store.puts.Load(); got != 8 {
		t.Fatalf("PutIfMatch calls = %d, want 8", got)
	}
}

func TestAllocateUnknownOutcomeObservesCommittedWrite(t *testing.T) {
	t.Parallel()

	base := memory.New()
	client := newTestClient(base)
	mustCreatePool(t, client, "prod", "10.0.0.0/16")

	store := &unknownAfterCommitStore{Storage: base}
	allocation, err := newTestClient(store).Allocate(t.Context(), "prod", AllocationSpec{
		ID:           testAllocationID,
		PrefixLength: 24,
	})
	assertNoError(t, err)

	if allocation.CIDR != netip.MustParsePrefix("10.0.0.0/24") {
		t.Fatalf("Allocate() CIDR = %s", allocation.CIDR)
	}

	if store.puts.Load() != 1 {
		t.Fatalf("PutIfMatch calls = %d, want 1", store.puts.Load())
	}

	allocations, err := client.ListAllocations(t.Context(), "prod")
	assertNoError(t, err)

	if len(allocations) != 1 {
		t.Fatalf("allocation count = %d, want 1", len(allocations))
	}
}

func TestAllocateNeverWritesPoolDocumentAndMissingReservationsDoesNotResurrect(t *testing.T) {
	t.Parallel()

	base := memory.New()
	client := newTestClient(base)
	mustCreatePool(t, client, "prod", "10.0.0.0/16")
	_, reservationsVersion, err := base.Get(t.Context(), reservationsKey("prod"))
	assertNoError(t, err)
	assertNoError(t, base.DeleteIfMatch(t.Context(), reservationsKey("prod"), reservationsVersion))

	recorder := &recordingStore{Storage: base}

	_, err = newTestClient(recorder).Allocate(t.Context(), "prod", AllocationSpec{
		ID:           testAllocationID,
		PrefixLength: 24,
	})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Allocate() error = %v, want ErrNotFound", err)
	}

	if writes := recorder.writeKeys(); len(writes) != 0 {
		t.Fatalf("Allocate() writes = %v, want none", writes)
	}

	// Restore the reservations document and prove normal Allocate writes only it.

	poolData, _, err := base.Get(t.Context(), poolKey("prod"))
	assertNoError(t, err)
	pool, err := decodePoolDocument(poolData, "prod")
	assertNoError(t, err)
	data, err := encodeReservationsDocument(reservationsDocument{
		PoolID: "prod", Incarnation: pool.Incarnation, Allocations: map[string]Allocation{},
	})
	assertNoError(t, err)
	_, err = base.CreateIfAbsent(t.Context(), reservationsKey("prod"), data)
	assertNoError(t, err)

	_, err = newTestClient(recorder).Allocate(t.Context(), "prod", AllocationSpec{
		ID:           testAllocationID,
		PrefixLength: 24,
	})
	assertNoError(t, err)

	for _, key := range recorder.writeKeys() {
		if key != reservationsKey("prod") {
			t.Fatalf("Allocate() wrote %q", key)
		}
	}
}

func TestAllocateRejectsUnsupportedSchemaWithoutWrites(t *testing.T) {
	t.Parallel()

	base := memory.New()
	client := newTestClient(base)
	mustCreatePool(t, client, "prod", "10.0.0.0/16")
	data, version, err := base.Get(t.Context(), reservationsKey("prod"))
	assertNoError(t, err)

	data = bytes.Replace(data, []byte(`"schema_version": 1`), []byte(`"schema_version": 99`), 1)
	_, err = base.PutIfMatch(t.Context(), reservationsKey("prod"), data, version)
	assertNoError(t, err)

	recorder := &recordingStore{Storage: base}

	_, err = newTestClient(recorder).Allocate(t.Context(), "prod", AllocationSpec{
		ID:           testAllocationID,
		PrefixLength: 24,
	})
	if !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("Allocate() error = %v, want ErrUnsupportedSchema", err)
	}

	if writes := recorder.writeKeys(); len(writes) != 0 {
		t.Fatalf("writes = %v, want none", writes)
	}
}

func TestAllocateCancellationStopsRetryWithoutPartialState(t *testing.T) {
	t.Parallel()

	base := memory.New()
	client := newTestClient(base)
	mustCreatePool(t, client, "prod", "10.0.0.0/16")

	ctx, cancel := context.WithCancel(t.Context())
	store := &permanentPreconditionStore{Storage: base}
	retrying := New(store, WithMaxAttempts(0), WithSleeper(func(context.Context, time.Duration) error {
		cancel()
		return ctx.Err()
	}))

	_, err := retrying.Allocate(ctx, "prod", AllocationSpec{ID: testAllocationID, PrefixLength: 24})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Allocate() error = %v, want context.Canceled", err)
	}

	allocations, listErr := client.ListAllocations(t.Context(), "prod")
	assertNoError(t, listErr)

	if len(allocations) != 0 {
		t.Fatalf("allocations after cancellation = %#v", allocations)
	}
}

func TestClientMalformedInputs(t *testing.T) {
	t.Parallel()

	client := newTestClient(memory.New())
	mustCreatePool(t, client, "prod", "10.0.0.0/16")

	tests := []struct {
		name string
		spec AllocationSpec
	}{
		{"invalid id", AllocationSpec{ID: "not-a-uuid", PrefixLength: 24}},
		{"reserved id", AllocationSpec{ID: "pool:user", PrefixLength: 24}},
		{"prefix too short", AllocationSpec{ID: testAllocationID, PrefixLength: 8}},
		{"outside pool", AllocationSpec{ID: testAllocationID, CIDR: netip.MustParsePrefix("192.0.2.0/24")}},
		{"mapped prefix", AllocationSpec{ID: testAllocationID, CIDR: netip.MustParsePrefix("::ffff:10.0.0.0/104")}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := client.Allocate(t.Context(), "prod", test.spec)
			if err == nil {
				t.Fatal("Allocate() error = nil")
			}
		})
	}
}

func newTestClient(store storage.Storage) *Client {
	seed := byte(testIncarnationSeed.Add(1))

	return New(
		store,
		WithClock(func() time.Time { return time.Unix(1, 0).UTC() }),
		WithRand(mathrand.New(mathrand.NewSource(int64(seed)))),
		WithSleeper(noSleep),
	)
}

func noSleep(ctx context.Context, _ time.Duration) error { return ctx.Err() }

func mustCreatePool(t *testing.T, client *Client, id, cidr string) Pool {
	t.Helper()
	pool, err := client.CreatePool(t.Context(), PoolSpec{
		ID:    id,
		CIDRs: []netip.Prefix{netip.MustParsePrefix(cidr)},
	})
	assertNoError(t, err)

	return pool
}

type allocationResult struct {
	allocation Allocation
	err        error
}

func runConcurrentAllocations(t *testing.T, count int, fn func() (Allocation, error)) []allocationResult {
	t.Helper()
	return runConcurrentAllocationsIndex(t, count, func(int) (Allocation, error) { return fn() })
}

func runConcurrentAllocationsIndex(
	t *testing.T,
	count int,
	fn func(index int) (Allocation, error),
) []allocationResult {
	t.Helper()

	results := make([]allocationResult, count)
	start := make(chan struct{})

	var wg sync.WaitGroup
	for index := range count {
		wg.Add(1)
		go func() {
			defer wg.Done()

			<-start

			results[index].allocation, results[index].err = fn(index)
		}()
	}

	close(start)
	wg.Wait()

	return results
}

type poolResult struct {
	pool Pool
	err  error
}

func runConcurrentPools(t *testing.T, clients []*Client, spec func(int) PoolSpec) []poolResult {
	t.Helper()

	results := make([]poolResult, len(clients))
	start := make(chan struct{})

	var wg sync.WaitGroup
	for index, client := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()

			<-start

			results[index].pool, results[index].err = client.CreatePool(t.Context(), spec(index))
		}()
	}

	close(start)
	wg.Wait()

	return results
}

func assertNoError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func assertConflictReason(t *testing.T, err error, reason string) {
	t.Helper()

	if !errors.Is(err, ErrConflict) {
		t.Fatalf("error = %v, want ErrConflict", err)
	}

	var opErr *OpError
	if !errors.As(err, &opErr) || opErr.Reason != reason {
		t.Fatalf("error = %#v, want reason %q", err, reason)
	}
}

func allocationsEqual(left, right Allocation) bool {
	return left.ID == right.ID &&
		left.PoolID == right.PoolID &&
		left.Request == right.Request &&
		left.CIDR == right.CIDR &&
		left.Description == right.Description &&
		maps.Equal(left.Labels, right.Labels) &&
		left.RequesterRef == right.RequesterRef &&
		left.CreatedAt.Equal(right.CreatedAt)
}

type permanentPreconditionStore struct {
	storage.Storage
	puts atomic.Int64
}

func (s *permanentPreconditionStore) PutIfMatch(
	context.Context,
	string,
	[]byte,
	storage.Version,
) (storage.Version, error) {
	s.puts.Add(1)
	return "", storage.ErrPreconditionFailed
}

type unknownAfterCommitStore struct {
	storage.Storage
	once sync.Once
	puts atomic.Int64
}

func (s *unknownAfterCommitStore) PutIfMatch(
	ctx context.Context,
	key string,
	data []byte,
	version storage.Version,
) (storage.Version, error) {
	s.puts.Add(1)

	next, err := s.Storage.PutIfMatch(ctx, key, data, version)
	if err != nil {
		return next, err
	}

	unknown := false

	s.once.Do(func() { unknown = true })

	if unknown {
		return "", fmt.Errorf("lost response: %w", storage.ErrUnknownOutcome)
	}

	return next, nil
}

type recordingStore struct {
	storage.Storage
	mu     sync.Mutex
	reads  []string
	writes []string
}

func (s *recordingStore) Get(
	ctx context.Context,
	key string,
) ([]byte, storage.Version, error) {
	s.recordRead(key)

	return s.Storage.Get(ctx, key)
}

func (s *recordingStore) List(ctx context.Context, prefix string) ([]string, error) {
	s.recordRead(prefix)

	return s.Storage.List(ctx, prefix)
}

func (s *recordingStore) CreateIfAbsent(
	ctx context.Context,
	key string,
	data []byte,
) (storage.Version, error) {
	s.record(key)
	return s.Storage.CreateIfAbsent(ctx, key, data)
}

func (s *recordingStore) PutIfMatch(
	ctx context.Context,
	key string,
	data []byte,
	version storage.Version,
) (storage.Version, error) {
	s.record(key)
	return s.Storage.PutIfMatch(ctx, key, data, version)
}

func (s *recordingStore) DeleteIfMatch(ctx context.Context, key string, version storage.Version) error {
	s.record(key)
	return s.Storage.DeleteIfMatch(ctx, key, version)
}

func (s *recordingStore) record(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.writes = append(s.writes, key)
}

func (s *recordingStore) recordRead(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.reads = append(s.reads, key)
}

func (s *recordingStore) readKeys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]string(nil), s.reads...)
}

func (s *recordingStore) writeKeys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]string(nil), s.writes...)
}

type fixedReader byte

func (r fixedReader) Read(p []byte) (int, error) {
	for index := range p {
		p[index] = byte(r)
	}

	return len(p), nil
}

var _ io.Reader = fixedReader(0)
