// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package run_test

import (
	"maps"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/run"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const testLog = "/var/lib/afakt-worker/logs/0123456789abcdef01234567.failed.log"

func refused(
	instance *workloads.WorkloadInstance, reason, message string,
) *workloads.WorkloadInstance {
	instance.Refusal = &workloads.WorkloadInstanceRefusal{
		WorkerName: "w1", Reason: reason, Message: &message, Count: 1,
	}

	return instance
}

func waiting(reason, message string) *workloads.WorkloadInstance {
	instance := new(workloads.WorkloadInstance)
	instance.Id, instance.WorkloadID = testInstanceID, testWorkloadID
	instance.State = workloads.WorkloadInstanceStateWaiting

	return refused(instance, reason, message)
}

// runInstances runs the command against a server that shows these instances in turn,
// and returns the exit status and everything on standard error.
func runInstances(
	t *testing.T, stderrOfCommand string, instances ...*workloads.WorkloadInstance,
) (int, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	fake := newFakeServer()
	fake.stderr, fake.instances = stderrOfCommand, instances

	// The command's standard error and afakt's messages share one terminal.
	err := run.Run(t.Context(), fake, baseRequest(fake, &stdout, &stderr, &stderr))
	code := cli.Exit(err, &stderr, cli.OutputMode{Format: "", Agent: false})

	if fake.stopCalls != 0 {
		t.Errorf("stopped the workload %d times", fake.stopCalls)
	}

	return code, stderr.String()
}

type diagnosticCase struct {
	stderr    string
	instances []*workloads.WorkloadInstance
	code      int
	want      string
}

func ended(
	outcome workloads.WorkloadInstanceOutcome, code int, reason string,
) []*workloads.WorkloadInstance {
	return []*workloads.WorkloadInstance{endedInstance(outcome, code, reason)}
}

// failedStarts are the instances that never got to run their command.
func failedStarts() map[string]diagnosticCase {
	failed := workloads.WorkloadInstanceOutcomeFailed

	return map[string]diagnosticCase{
		"a failed boot says where its log is, and on which host": {
			stderr: "",
			instances: []*workloads.WorkloadInstance{refused(
				endedInstance(failed, -1, "BootFailed"),
				"BootFailed", "the workload ended: its log is "+testLog,
			)},
			code: 125,
			want: "error: workload-failed: workload ended with outcome Failed (reason: BootFailed)" +
				" on the host of worker w1: the workload ended: its log is " + testLog + "\n",
		},
		"words of an earlier try say nothing about this end": {
			stderr: "",
			instances: []*workloads.WorkloadInstance{refused(
				endedInstance(failed, -1, "BootFailed"), "PreparationFailed", "old",
			)},
			code: 125,
			want: "error: workload-failed: workload ended with outcome Failed (reason: BootFailed)\n",
		},
		"a worker that can't take the instance says why, once": {
			stderr: "",
			instances: []*workloads.WorkloadInstance{
				waiting("PreparationFailed", "no\x1b[2J room in C:\\data"),
				waiting("PreparationFailed", "no\x1b[2J room in C:\\data"),
				endedInstance(workloads.WorkloadInstanceOutcomeSucceeded, 0, ""),
			},
			code: 0,
			want: "warning: worker w1 didn't take the instance (PreparationFailed): " +
				"no\\x1b[2J room in C:\\data; the server tries again\n",
		},
		"an image that no worker finds": {
			stderr: "",
			instances: []*workloads.WorkloadInstance{refused(
				endedInstance(failed, -1, "ImageNotFound"), "ImageNotFound", "manifest unknown",
			)},
			code: 125,
			want: "error: workload-failed: workload ended with outcome Failed (reason: ImageNotFound)" +
				" on the host of worker w1: manifest unknown\n",
		},
	}
}

// commandEnds are the instances whose command ran or couldn't run.
func commandEnds() map[string]diagnosticCase {
	failed := workloads.WorkloadInstanceOutcomeFailed
	stopped := workloads.WorkloadInstanceOutcomeStopped

	return map[string]diagnosticCase{
		"a kill that nobody asked afakt for names the memory": {
			stderr:    "",
			instances: ended(failed, 137, ""),
			code:      137,
			want: "error: command-killed: if nobody killed the command, the workload may " +
				"have run out of memory: it has 4GiB\n",
		},
		"a stop of the instance says nothing about memory": {
			stderr:    "",
			instances: ended(stopped, -1, "Stopped"),
			code:      125,
			want:      "error: workload-failed: workload ended with outcome Stopped (reason: Stopped)\n",
		},
		"a missing program": {
			stderr:    "afakt-entrypoint: program not found: agnet\n",
			instances: ended(failed, 127, ""),
			code:      127,
			want:      "afakt-entrypoint: program not found: agnet\n",
		},
		"a program that can't run": {
			stderr:    "afakt-entrypoint: run /etc/hostname: permission denied\n",
			instances: ended(failed, 126, ""),
			code:      126,
			want:      "afakt-entrypoint: run /etc/hostname: permission denied\n",
		},
	}
}

func TestRunSaysWhyItFailed(t *testing.T) {
	t.Parallel()

	cases := failedStarts()
	maps.Copy(cases, commandEnds())

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			code, shown := runInstances(t, test.stderr, test.instances...)
			if code != test.code || shown != test.want {
				t.Errorf("code %d (want %d), stderr %q (want %q)",
					code, test.code, shown, test.want)
			}
		})
	}
}
