// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package storagetest

import (
	"slices"
	"testing"

	"github.com/appvia/ipam/storage"
)

func runSpecialKeyRoundTrip(t *testing.T, newStore func(t *testing.T) storage.Storage) {
	t.Helper()

	t.Run("AC-35 special characters round trip as a literal key", func(t *testing.T) {
		t.Parallel()

		store := newStore(t)
		key := "pools/a b%2F+#&=\u00e9"

		createdVersion, err := store.CreateIfAbsent(t.Context(), key, []byte("original"))
		assertNoError(t, err)

		data, version, err := store.Get(t.Context(), key)
		assertNoError(t, err)
		assertBytesEqual(t, data, []byte("original"))

		if version != createdVersion {
			t.Fatalf("Get() version = %q, want %q", version, createdVersion)
		}

		replacedVersion, err := store.PutIfMatch(t.Context(), key, []byte("replacement"), version)
		assertNoError(t, err)

		keys, err := store.List(t.Context(), "pools/a b%")
		assertNoError(t, err)

		if !slices.Equal(keys, []string{key}) {
			t.Fatalf("List() = %v, want only %q", keys, key)
		}

		data, version, err = store.Get(t.Context(), key)
		assertNoError(t, err)
		assertBytesEqual(t, data, []byte("replacement"))

		if version != replacedVersion {
			t.Fatalf("Get() version = %q, want replaced version %q", version, replacedVersion)
		}

		assertNoError(t, store.DeleteIfMatch(t.Context(), key, replacedVersion))

		_, _, err = store.Get(t.Context(), key)
		assertErrorIs(t, err, storage.ErrNotFound)
	})
}
