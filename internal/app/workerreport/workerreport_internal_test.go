// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerreport

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestRecovery(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var lines strings.Builder

		start := time.Now()
		log := slog.New(slog.NewTextHandler(&lines, nil))
		failures := []error{os.ErrInvalid, os.ErrInvalid, os.ErrPermission}

		open := func(context.Context) (*Identity, error) {
			if len(failures) == 0 {
				return &Identity{ID: "mine", Run: 1, Close: nil}, nil
			}

			err := failures[0]
			failures = failures[1:]

			return nil, err
		}

		got := Acquire(t.Context(), log, open)
		text := lines.String()

		if got == nil || time.Since(start) != 30*time.Second ||
			strings.Count(text, "state=unresolved") != 2 ||
			!strings.Contains(text, "id=mine run=1") || strings.Count(text, "state=ended") != 1 {
			t.Fatalf("after %s: %s", time.Since(start), text)
		}
	})
}
