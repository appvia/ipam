// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package document

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCodecPoolV3RoundTrip(t *testing.T) {
	t.Parallel()

	given := Pool{
		SchemaVersion: SchemaVersionV3,
		Kind:          "pool",
		PoolID:        "prod-main",
		Incarnation:   "0123456789abcdef0123456789abcdef",
		Family:        4,
		Parent:        nil,
		Description:   "production",
		Labels:        map[string]string{"team": "platform"},
		Strategy:      "best-fit",
		MigrationCIDRs: []string{
			"10.0.0.0/16",
			"10.2.0.0/16",
		},
	}

	encoded, err := EncodePoolV3(given)
	if err != nil {
		t.Fatalf("EncodePoolV3() unexpected error: %v", err)
	}

	assertContains(t, encoded,
		`"schema_version": 3`,
		`"migration_cidrs": [`,
		`"strategy": "best-fit"`,
	)
	assertForbiddenFieldsAbsent(t, encoded, `"cidrs"`)

	decoded, err := DecodePoolV3(encoded, given.PoolID)
	if err != nil {
		t.Fatalf("DecodePoolV3() unexpected error: %v", err)
	}

	reencoded, err := EncodePoolV3(decoded)
	if err != nil {
		t.Fatalf("EncodePoolV3() after decode unexpected error: %v", err)
	}

	if string(reencoded) != string(encoded) {
		t.Fatalf("pool v3 round trip changed bytes:\nfirst:\n%s\nsecond:\n%s", encoded, reencoded)
	}

	if _, err := DecodePool(encoded, given.PoolID); !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("legacy DecodePool() error = %v, want unsupported schema", err)
	}
}

func TestCodecAllocationsV4RoundTrip(t *testing.T) {
	t.Parallel()

	given := Allocations{
		SchemaVersion: SchemaVersionV4,
		Kind:          "allocations",
		PoolID:        "prod-main",
		Incarnation:   "0123456789abcdef0123456789abcdef",
		Ranges: map[string]Range{
			"primary": {CIDR: "10.0.0.0/16"},
		},
		RangeRevision: "fedcba9876543210fedcba9876543210",
		Allocations: map[string]Allocation{
			"018f22e2-1865-7be8-9f45-35d90607d0f7": {
				Request:     Request{Kind: "next", PrefixLength: 24},
				CIDR:        "10.0.0.0/24",
				Description: "application",
				Labels:      map[string]string{},
				CreatedAt:   time.Date(2026, time.October, 30, 12, 0, 0, 0, time.UTC),
			},
		},
		Released: map[string]string{},
	}

	encoded, err := EncodeAllocationsV4(given)
	if err != nil {
		t.Fatalf("EncodeAllocationsV4() unexpected error: %v", err)
	}

	assertContains(t, encoded,
		`"schema_version": 4`,
		`"ranges": {`,
		`"range_revision": "fedcba9876543210fedcba9876543210"`,
	)

	decoded, err := DecodeAllocationsV4(encoded, given.PoolID)
	if err != nil {
		t.Fatalf("DecodeAllocationsV4() unexpected error: %v", err)
	}

	reencoded, err := EncodeAllocationsV4(decoded)
	if err != nil {
		t.Fatalf("EncodeAllocationsV4() after decode unexpected error: %v", err)
	}

	if string(reencoded) != string(encoded) {
		t.Fatalf("allocations v4 round trip changed bytes:\nfirst:\n%s\nsecond:\n%s", encoded, reencoded)
	}

	if _, err := DecodeAllocations(encoded, given.PoolID); !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("legacy DecodeAllocations() error = %v, want unsupported schema", err)
	}
}

func TestCodecV3V4FixturesAreStable(t *testing.T) {
	t.Parallel()

	poolData, err := os.ReadFile(filepath.Join("testdata", "pool_v3.json"))
	if err != nil {
		t.Fatalf("read pool v3 fixture: %v", err)
	}

	func() {
		validPool := `{"schema_version":3,"kind":"pool","pool_id":"prod-main","incarnation":"0123456789abcdef0123456789abcdef","family":4,"parent":null,"description":"","labels":{},"strategy":"best-fit","migration_cidrs":["10.0.0.0/16"]}`
		validState := `{"schema_version":4,"kind":"allocations","pool_id":"prod-main","incarnation":"0123456789abcdef0123456789abcdef","ranges":{"primary":{"cidr":"10.0.0.0/16"}},"range_revision":"fedcba9876543210fedcba9876543210","allocations":{},"cooldown":null,"released":{}}`

		tests := []struct {
			name   string
			decode func([]byte) error
			data   string
		}{
			{
				name: "AC-43 v3 pool carries legacy cidrs",
				decode: func(data []byte) error {
					_, err := DecodePoolV3(data, "prod-main")

					return err
				},
				data: `{"schema_version":3,"kind":"pool","pool_id":"prod-main","incarnation":"0123456789abcdef0123456789abcdef","family":4,"cidrs":["10.0.0.0/16"],"parent":null,"description":"","labels":{},"strategy":"best-fit","migration_cidrs":["10.0.0.0/16"]}`,
			},
			{
				name: "AC-43 v3 pool missing frozen source",
				decode: func(data []byte) error {
					_, err := DecodePoolV3(data, "prod-main")

					return err
				},
				data: `{"schema_version":3,"kind":"pool","pool_id":"prod-main","incarnation":"0123456789abcdef0123456789abcdef","family":4,"parent":null,"description":"","labels":{},"strategy":"best-fit"}`,
			},
			{
				name: "AC-43 v4 ranges is not an object",
				decode: func(data []byte) error {
					_, err := DecodeAllocationsV4(data, "prod-main")

					return err
				},
				data: `{"schema_version":4,"kind":"allocations","pool_id":"prod-main","incarnation":"0123456789abcdef0123456789abcdef","ranges":[],"range_revision":"fedcba9876543210fedcba9876543210","allocations":{},"cooldown":null,"released":{}}`,
			},
			{
				name: "AC-43 v4 range has unknown field",
				decode: func(data []byte) error {
					_, err := DecodeAllocationsV4(data, "prod-main")

					return err
				},
				data: `{"schema_version":4,"kind":"allocations","pool_id":"prod-main","incarnation":"0123456789abcdef0123456789abcdef","ranges":{"primary":{"cidr":"10.0.0.0/16","prefix_length":24}},"range_revision":"fedcba9876543210fedcba9876543210","allocations":{},"cooldown":null,"released":{}}`,
			},
			{
				name: "AC-43 v4 duplicate range name",
				decode: func(data []byte) error {
					_, err := DecodeAllocationsV4(data, "prod-main")

					return err
				},
				data: `{"schema_version":4,"kind":"allocations","pool_id":"prod-main","incarnation":"0123456789abcdef0123456789abcdef","ranges":{"primary":{"cidr":"10.0.0.0/16"},"primary":{"cidr":"10.2.0.0/16"}},"range_revision":"fedcba9876543210fedcba9876543210","allocations":{},"cooldown":null,"released":{}}`,
			},
			{
				name: "AC-43 v4 invalid revision",
				decode: func(data []byte) error {
					_, err := DecodeAllocationsV4(data, "prod-main")

					return err
				},
				data: `{"schema_version":4,"kind":"allocations","pool_id":"prod-main","incarnation":"0123456789abcdef0123456789abcdef","ranges":{"primary":{"cidr":"10.0.0.0/16"}},"range_revision":"FEDCBA9876543210FEDCBA9876543210","allocations":{},"cooldown":null,"released":{}}`,
			},
			{
				name: "AC-43, AC-44, AC-45 old pool codec rejects v3",
				decode: func(data []byte) error {
					_, err := DecodePool(data, "prod-main")

					return err
				},
				data: validPool,
			},
			{
				name: "AC-43, AC-44, AC-45 old state codec rejects v4",
				decode: func(data []byte) error {
					_, err := DecodeAllocations(data, "prod-main")

					return err
				},
				data: validState,
			},
		}

		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				err := test.decode([]byte(test.data))
				if err == nil {
					t.Fatal("decode unexpectedly succeeded")
				}

				if strings.Contains(test.name, "old ") {
					if !errors.Is(err, ErrUnsupportedSchema) {
						t.Fatalf("old codec error = %v, want unsupported schema", err)
					}

					return
				}

				if !errors.Is(err, ErrInvalidDocument) {
					t.Fatalf("new codec error = %v, want invalid document", err)
				}
			})
		}
	}()

	pool, err := DecodePoolV3(poolData, "prod-main")
	if err != nil {
		t.Fatalf("DecodePoolV3() fixture: %v", err)
	}

	poolAgain, err := EncodePoolV3(pool)
	if err != nil {
		t.Fatalf("EncodePoolV3() fixture: %v", err)
	}

	if string(poolAgain) != string(poolData) {
		t.Fatalf("pool v3 fixture changed bytes:\n%s", poolAgain)
	}

	stateData, err := os.ReadFile(filepath.Join("testdata", "allocations_v4.json"))
	if err != nil {
		t.Fatalf("read allocations v4 fixture: %v", err)
	}

	state, err := DecodeAllocationsV4(stateData, "prod-main")
	if err != nil {
		t.Fatalf("DecodeAllocationsV4() fixture: %v", err)
	}

	stateAgain, err := EncodeAllocationsV4(state)
	if err != nil {
		t.Fatalf("EncodeAllocationsV4() fixture: %v", err)
	}

	if string(stateAgain) != string(stateData) {
		t.Fatalf("allocations v4 fixture changed bytes:\n%s", stateAgain)
	}
}
