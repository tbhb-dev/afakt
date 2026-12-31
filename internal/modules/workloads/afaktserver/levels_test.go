// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"log/slog"
	"strconv"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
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
	module, _ := run(
		t, slog.New(slog.DiscardHandler),
		secretstest.NewWorkloadGrants(), t.TempDir(), noSignatures(), nil,
	)
	runs, keys := int64(0), 0

	rapid.Check(t, func(trial *rapid.T) {
		runs++

		newest, levels := map[string]int{}, map[string]string{}
		send := func(name string, sequence int, level string) {
			var report workloads.Report

			report.ID, report.Name, report.Version = workers[name], name, testVersion
			report.OS, report.Architecture, report.Run = "windows", "amd64", runs
			report.Sequence, report.IsolationLevel = sequence, level
			report.NotReadyReason = "TakesNoLaunchesYet"

			// The wait for an answer isn't part of this, only the save before it.
			_, err := module.Reports().Report(t.Context(), report)
			if err != nil {
				trial.Fatal(err)
			}

			if sequence > newest[name] {
				newest[name], levels[name] = sequence, level
			}
		}
		send("desktop", 1, "")
		send("laptop", 1, "")

		for step := range rapid.IntRange(1, 4).Draw(trial, "reports") {
			send(
				rapid.SampledFrom([]string{"desktop", "laptop"}).Draw(trial, "worker"),
				rapid.IntRange(1, 5).Draw(trial, "sequence"),
				rapid.SampledFrom([]string{"", workloads.HyperVGroup}).Draw(trial, "level"),
			)

			keys++

			got := statedLevel(t, trial, module, strconv.Itoa(keys))

			want := levels["desktop"]
			if want == "" {
				want = levels["laptop"]
			}

			if got != want {
				trial.Fatalf("after report %d: level %q; want %q", step, got, want)
			}
		}
	})
}

// statedLevel creates a workload with key, and returns the level that the create states.
func statedLevel(t *testing.T, trial *rapid.T, module *afaktserver.Module, key string) string {
	t.Helper()

	var request workloads.CreateWorkloadRequest

	request.TTL, request.RequestKey = time.Hour, key
	request.Spec.Type = "job"
	request.Spec.Resources.VCPUs, request.Spec.Resources.Memory = 1, "1GiB"
	request.Spec.Containers = []workloads.JobContainer{{
		Name: mainContainer, Command: nil, Image: image, StdinContent: nil,
	}}

	_, level, err := module.CreateWorkload(t.Context(), request)
	if err != nil {
		trial.Fatal(err)
	}

	return level
}
