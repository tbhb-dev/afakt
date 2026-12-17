// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/port"
)

// Run checks event persistence against an empty store.
func Run(t *testing.T, store port.Store) {
	t.Helper()

	events := []string{"first", "it's the second"}
	for i, body := range events {
		err := store.WriteEvent(t.Context(), int64(i+1), body)
		if err != nil {
			t.Fatal(err)
		}
	}

	for i, want := range events {
		seq := int64(i + 1)

		got, err := store.ReadEvent(t.Context(), seq)
		if err != nil {
			t.Fatal(err)
		}

		if got != want {
			t.Fatalf("read event %d = %q, want %q", seq, got, want)
		}
	}
}
