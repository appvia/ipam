// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package storagetest

import (
	"bytes"
	"errors"
	"testing"
)

func assertNoError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func assertErrorIs(t *testing.T, err, target error) {
	t.Helper()

	if !errors.Is(err, target) {
		t.Fatalf("error = %v, want errors.Is(_, %v)", err, target)
	}
}

func assertOneOfErrors(t *testing.T, err error, targets ...error) {
	t.Helper()

	for _, target := range targets {
		if errors.Is(err, target) {
			return
		}
	}

	t.Fatalf("error = %v, want one of %v", err, targets)
}

func assertBytesEqual(t *testing.T, got, want []byte) {
	t.Helper()

	if !bytes.Equal(got, want) {
		t.Fatalf("data = %q, want %q", got, want)
	}
}
