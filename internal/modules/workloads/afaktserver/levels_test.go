// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"log/slog"
	"strconv"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Safety: after any reports in any order, a create states the weaker level exactly if
// some worker's newest report has it.
func TestLevelFollowsNewestReport(t *testing.T) {
	t.Parallel()

	workers := map[string]string{
		"desktop": "worker_01kc000000e008000000000004",
		"laptop":  "worker_01kc000000e008000000000005",
	}

	// One server serves every check, so each starts its workers on a new run.
	module, _ := run(t, slog.New(slog.DiscardHandler))
	runs, keys := int64(0), 0

	rapid.Check(t, func(r *rapid.T) {
		runs++

		newest, levels := map[string]int{}, map[string]string{}
		send := func(name string, sequence int, level string) {
			var report workloads.Report

			report.ID, report.Name, report.Version = workers[name], name, "test"
			report.OS, report.Architecture, report.Run = "windows", "amd64", runs
			report.Sequence, report.IsolationLevel = sequence, level
			report.NotReadyReason = "TakesNoLaunchesYet"

			// The wait for an answer isn't part of this, only the save before it.
			_, err := module.Reports().Report(t.Context(), report)
			if err != nil {
				r.Fatal(err)
			}

			if sequence > newest[name] {
				newest[name], levels[name] = sequence, level
			}
		}
		send("desktop", 1, "")
		send("laptop", 1, "")

		for step := range rapid.IntRange(1, 4).Draw(r, "reports") {
			send(
				rapid.SampledFrom([]string{"desktop", "laptop"}).Draw(r, "worker"),
				rapid.IntRange(1, 5).Draw(r, "sequence"),
				rapid.SampledFrom([]string{"", workloads.HyperVGroup}).Draw(r, "level"),
			)

			var request workloads.CreateWorkloadRequest

			keys++
			request.TTL, request.RequestKey = time.Hour, strconv.Itoa(keys)
			request.Spec.Type = "job"
			request.Spec.Resources.VCPUs, request.Spec.Resources.Memory = 1, "1GiB"
			request.Spec.Containers = []workloads.JobContainer{{
				Name: "main", Command: nil, Image: image,
			}}

			_, got, err := module.CreateWorkload(t.Context(), request)
			if err != nil {
				r.Fatal(step, err)
			}

			want := levels["desktop"]
			if want == "" {
				want = levels["laptop"]
			}

			if got != want {
				r.Fatalf("after report %d: level %q; want %q", step, got, want)
			}
		}
	})
}
