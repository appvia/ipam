// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package ipam

import (
	"net/netip"
	"testing"

	"github.com/appvia/ipam/storage/memory"
)

// @spec POOLS-R003.S5
func TestPOOLS_R003_S5AdjacentRootPoolsBecomeUsable(t *testing.T) {
	t.Parallel()

	store := memory.New()
	client := newTestClient(store)

	first := mustCreatePool(t, client, "first", "192.0.2.0/25")
	second := mustCreatePool(t, client, "second", "192.0.2.128/25")

	for _, want := range []struct {
		id   string
		cidr netip.Prefix
	}{
		{id: first.ID, cidr: netip.MustParsePrefix("192.0.2.0/25")},
		{id: second.ID, cidr: netip.MustParsePrefix("192.0.2.128/25")},
	} {
		got, err := client.GetPool(t.Context(), want.id)
		assertNoError(t, err)

		if len(got.CIDRs) != 1 || got.CIDRs[0] != want.cidr {
			t.Fatalf("GetPool(%q) CIDRs = %v, want [%s]", want.id, got.CIDRs, want.cidr)
		}

		documents, err := client.readPoolDocuments(t.Context(), want.id)
		assertNoError(t, err)

		if !documents.usable() {
			t.Fatalf("root pool %q is not usable", want.id)
		}
	}
}
