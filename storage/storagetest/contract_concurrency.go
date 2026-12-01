// Copyright 2026 Appvia Ltd.
// SPDX-License-Identifier: Apache-2.0

package storagetest

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/appvia/ipam/storage"
)

type indexedResult[T any] struct {
	index int
	value T
}

type conditionalWriteResult struct {
	version storage.Version
	err     error
}

func runConcurrentCreates(t *testing.T, newStore func(t *testing.T) storage.Storage) {
	t.Helper()

	t.Run("AC-32 concurrent creates allow exactly one winner", func(t *testing.T) {
		t.Parallel()

		const writerCount = 8

		store := newStore(t)
		results := runTogether(t, writerCount, func(index int) conditionalWriteResult {
			version, err := store.CreateIfAbsent(
				t.Context(),
				"object",
				[]byte(fmt.Sprintf("writer-%d", index)),
			)

			return conditionalWriteResult{version: version, err: err}
		})

		winner := -1

		for index, result := range results {
			switch {
			case result.err == nil:
				if winner != -1 {
					t.Fatalf("successful CreateIfAbsent() calls = at least 2, want 1")
				}

				winner = index
			case errors.Is(result.err, storage.ErrPreconditionFailed):
			default:
				t.Fatalf("CreateIfAbsent() error = %v, want nil or %v", result.err, storage.ErrPreconditionFailed)
			}
		}

		if winner == -1 {
			t.Fatal("successful CreateIfAbsent() calls = 0, want 1")
		}

		data, version, err := store.Get(t.Context(), "object")
		assertNoError(t, err)
		assertBytesEqual(t, data, []byte(fmt.Sprintf("writer-%d", winner)))

		if version != results[winner].version {
			t.Fatalf("Get() version = %q, want winning version %q", version, results[winner].version)
		}
	})
}

func runPutDeleteRace(
	t *testing.T,
	newStore func(t *testing.T) storage.Storage,
	skipConditionalDelete func(t *testing.T),
) {
	t.Helper()

	t.Run("AC-33 concurrent put and delete allow exactly one winner", func(t *testing.T) {
		t.Parallel()
		skipConditionalDelete(t)

		store := newStore(t)
		initialVersion, err := store.CreateIfAbsent(t.Context(), "object", []byte("original"))
		assertNoError(t, err)

		results := runTogether(t, 2, func(index int) conditionalWriteResult {
			if index == 0 {
				version, putErr := store.PutIfMatch(
					t.Context(),
					"object",
					[]byte("replacement"),
					initialVersion,
				)

				return conditionalWriteResult{version: version, err: putErr}
			}

			return conditionalWriteResult{
				err: store.DeleteIfMatch(t.Context(), "object", initialVersion),
			}
		})

		put, deleteResult := results[0], results[1]
		switch {
		case put.err == nil && deleteResult.err != nil:
			assertErrorIs(t, deleteResult.err, storage.ErrPreconditionFailed)

			data, version, getErr := store.Get(t.Context(), "object")
			assertNoError(t, getErr)
			assertBytesEqual(t, data, []byte("replacement"))

			if version != put.version {
				t.Fatalf("Get() version = %q, want winning PutIfMatch() version %q", version, put.version)
			}
		case put.err != nil && deleteResult.err == nil:
			assertOneOfErrors(t, put.err, storage.ErrNotFound, storage.ErrPreconditionFailed)

			_, _, getErr := store.Get(t.Context(), "object")
			assertErrorIs(t, getErr, storage.ErrNotFound)
		default:
			t.Fatalf(
				"PutIfMatch() error = %v, DeleteIfMatch() error = %v, want exactly one nil error",
				put.err,
				deleteResult.err,
			)
		}
	})
}

func runConcurrentPuts(t *testing.T, newStore func(t *testing.T) storage.Storage) {
	t.Helper()

	t.Run("concurrent puts with one version allow exactly one writer", func(t *testing.T) {
		t.Parallel()

		const writerCount = 8

		store := newStore(t)
		version, err := store.CreateIfAbsent(t.Context(), "object", []byte("first"))
		assertNoError(t, err)

		results := runTogether(t, writerCount, func(int) error {
			_, putErr := store.PutIfMatch(
				t.Context(),
				"object",
				[]byte("writer"),
				version,
			)

			return putErr
		})

		successes := 0
		preconditionFailures := 0

		for _, result := range results {
			switch {
			case result == nil:
				successes++
			case errors.Is(result, storage.ErrPreconditionFailed):
				preconditionFailures++
			default:
				t.Fatalf("PutIfMatch() error = %v, want nil or %v", result, storage.ErrPreconditionFailed)
			}
		}

		if successes != 1 {
			t.Fatalf("successful PutIfMatch() calls = %d, want 1", successes)
		}

		if preconditionFailures != writerCount-1 {
			t.Fatalf("precondition failures = %d, want %d", preconditionFailures, writerCount-1)
		}
	})
}

func runTogether[T any](t *testing.T, workers int, run func(index int) T) []T {
	t.Helper()

	start := make(chan struct{})
	results := make(chan indexedResult[T], workers)

	var ready sync.WaitGroup
	ready.Add(workers)

	for index := range workers {
		go func() {
			ready.Done()
			<-start

			results <- indexedResult[T]{index: index, value: run(index)}
		}()
	}

	ready.Wait()
	close(start)

	ordered := make([]T, workers)

	for range workers {
		result := <-results
		ordered[result.index] = result.value
	}

	return ordered
}
