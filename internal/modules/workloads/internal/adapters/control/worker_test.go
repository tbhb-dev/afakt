// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package control_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
)

// Whatever order runs of workers ask in, only the highest one seen so far of the
// booting worker gets in, and each higher one is stored before that.
func TestNewestAdmitsNoOlderRun(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		var kept []int64

		full := false
		newest := control.NewNewest(workloads.WorkerRun{ID: "a", Run: 3}, func(run int64) error {
			if full {
				return errors.New("the disk is full")
			}

			kept = append(kept, run)

			return nil
		})
		highest := int64(3)

		for range rapid.IntRange(1, 30).Draw(t, "requests") {
			asker := workloads.WorkerRun{
				ID:  rapid.SampledFrom([]string{"a", "a", "a", "b", ""}).Draw(t, "worker"),
				Run: rapid.Int64Range(0, 8).Draw(t, "run"),
			}
			full = rapid.Bool().Draw(t, "full")

			want := asker.ID == "a" && (asker.Run == highest || asker.Run > highest && !full)
			if got := newest.Admit(asker); got != want {
				t.Fatalf("Admit(%v) with %d seen = %t", asker, highest, got)
			}

			if want && asker.Run > highest {
				highest = asker.Run

				if !slices.Contains(kept, highest) {
					t.Fatalf("admitted run %d without storing it", highest)
				}
			}
		}
	})
}

func TestWorkerCrossesTheSocket(t *testing.T) {
	t.Parallel()

	asker := workloads.WorkerRun{ID: "worker_01", Run: 41}

	got, err := control.ReadWorker(bytes.NewReader(control.AppendWorker(nil, asker)))
	if err != nil || got != asker {
		t.Fatalf("read = %v, %v, want %v", got, err, asker)
	}

	for name, request := range map[string][]byte{
		"nothing":   control.AppendWorker(nil, workloads.WorkerRun{ID: "", Run: 1}),
		"too long":  control.AppendWorker(nil, workloads.WorkerRun{ID: strings.Repeat("a", 256), Run: 1}),
		"cut":       control.AppendWorker(nil, asker)[:12],
		"no run":    control.AppendWorker(nil, workloads.WorkerRun{ID: "a", Run: 0}),
		"huge run":  control.AppendWorker(nil, workloads.WorkerRun{ID: "a", Run: -1}),
		"no number": {1},
	} {
		_, err := control.ReadWorker(bytes.NewReader(request))
		if err == nil {
			t.Errorf("%s: read a worker", name)
		}
	}
}
