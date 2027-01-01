// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package result_test

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/cli/af/agent/result"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/agents"
)

const (
	launchID   = "agent_launch_01kc000000e008000000000001"
	workloadID = "workload_01kc000000e008000000000002"
	workerID   = "worker_01kc000000e008000000000003"
	socket     = `afakt-next --socket 'C:\s'` // A backslash shows a second escape.
	view       = "af-next workload view " + workloadID

	failedCode, timedOutCode, maybe = "launch-failed", "launch-timed-out", "may be missing"
)

// shown is a launch that ended as outcome for reason, and whether its worker claimed it.
func shown(
	outcome agents.AgentLaunchResultOutcome, reason string, claimed bool,
) agents.AgentLaunchResult {
	launch := agents.AgentLaunchResult{
		Requester: nil, RequesterClaims: nil,
		LaunchID: launchID, Worker: "", WorkloadID: workloadID, Outcome: outcome, ExitCode: nil,
		Stdout: "the start", Stderr: "", Reason: reason, Message: nil, Patch: nil,
	}
	if claimed {
		launch.Worker = workerID
	}

	return launch
}

// After any outcome but a success, the command says the outcome, the reason, whether
// output is missing, and whether the workload may still run.
func TestFailureMessage(t *testing.T) {
	t.Parallel()

	for _, cases := range []map[string]failure{failures(), unstarted()} {
		for name, test := range cases {
			check(t, name, test.launch, test.code, test.hint, test.says)
		}
	}
}

// failure is a launch that didn't succeed, and what the command says about it.
type failure struct {
	launch agents.AgentLaunchResult
	code   string
	says   []string
	hint   string
}

// failures has a launch for each thing that a message can say of an agent that ran.
func failures() map[string]failure {
	const (
		failed   = agents.AgentLaunchResultOutcomeFailed
		timedOut = agents.AgentLaunchResultOutcomeTimedOut
		lost     = agents.AgentLaunchResultOutcomeLost

		stopped = "Its workload doesn't run anymore."
		running = "Its workload " + workloadID + " on the worker " + workerID + " may still run: " + view
	)

	return map[string]failure{
		"too much output": {
			shown(failed, "OutputTooLarge", true), failedCode,
			[]string{"the rest of its output is missing", "may not be gone yet"},
			view,
		},
		"output lost on its way": {
			shown(failed, "OutputMissing", true), failedCode,
			[]string{"didn't reach the server", stopped},
			"",
		},
		"no answer": {
			shown(failed, "AnswerMissing", true), failedCode,
			[]string{"ended without an answer", stopped},
			"",
		},
		"the harness failed": {
			shown(failed, "HarnessFailed", true), failedCode,
			[]string{"reports no missing output", stopped},
			"",
		},
		"not removed": {
			shown(failed, "WorkloadNotRemoved", true), failedCode,
			[]string{maybe, running},
			view,
		},
		"no patch, not confirmed gone": {
			shown(failed, "PatchMissingWorkloadMayStillRun", true), failedCode,
			[]string{maybe, running},
			view,
		},
		"over its time": {
			shown(timedOut, "TimeLimit", true), timedOutCode,
			[]string{maybe, stopped},
			"",
		},
		"over its time, not confirmed gone": {
			shown(timedOut, "TimeLimitWorkloadMayStillRun", true), timedOutCode,
			[]string{running},
			view,
		},
		"lost": {
			shown(lost, "ExitUnknown", true), "launch-lost",
			[]string{maybe, running},
			view,
		},
	}
}

// unstarted has the launches in which no agent ran, and one that a newer server ended.
func unstarted() map[string]failure {
	const (
		failed = agents.AgentLaunchResultOutcomeFailed
		noRun  = "The agent didn't run"
		store  = " secret create github-packages-token NAME"
	)

	withMessage := func(reason, detail string) agents.AgentLaunchResult {
		launch := shown(failed, reason, false)
		launch.WorkloadID, launch.Message = "", &detail

		return launch
	}

	return map[string]failure{
		"no worker took it": {
			shown(
				agents.AgentLaunchResultOutcomeTimedOut,
				"ActivityNotStarted",
				false,
			),
			timedOutCode,
			[]string{"No worker took it in time, so the agent didn't run"},
			"",
		},
		"no start": {shown(failed, "WorkloadNotStarted", true), failedCode, []string{noRun}, ""},
		"no repository": {
			shown(failed, "RepositoryRefused", true), failedCode, []string{noRun}, "",
		},
		"no image token": {
			withMessage("ImageTokenMissing", "missing token. Store one with afakt-next"+store),
			failedCode,
			[]string{noRun, "missing token", socket + store},
			socket + store,
		},
		"image token refused": {
			withMessage("ImageTokenRefused", "refused token. Store one with afakt-next"+store),
			failedCode,
			[]string{noRun, "refused token", socket + store},
			socket + store,
		},
		"image not found": {
			withMessage("ImageNotFound", "registry doesn't have image"),
			failedCode,
			[]string{noRun, "registry doesn't have image"},
			"",
		},
		"image processor mismatch": {
			withMessage("ImageProcessorMismatch", "no build for workers"),
			failedCode,
			[]string{noRun, "no build for workers"},
			"",
		},
		"a reason of a newer server": {
			shown("Refused", "Twin", false), failedCode, []string{"ended as Refused"}, "",
		},
	}
}

// check shows one launch, and checks the failure that it gives.
func check(
	t *testing.T, name string, launch agents.AgentLaunchResult, code, hint string, says []string,
) {
	t.Helper()

	var out, errOut strings.Builder

	shownAs := result.View{
		Format: cli.ModePlain, Out: &out, ErrOut: &errOut, Screen: nil,
		Invocation:       func() string { return "af-next" },
		SecretInvocation: func() string { return socket },
	}

	err := result.Show(shownAs, launch)
	if err == nil {
		t.Errorf("%s: no failure", name)

		return
	}

	got, _ := cli.ErrorCode(err)
	message := err.Error()

	if got != code || out.String() != "the start" || errOut.String() != "" ||
		cli.Hint(err) != hint {
		t.Errorf("%s: %q, out %q, err %q, hint %q", name, got, out.String(), message, cli.Hint(err))
	}

	for _, want := range append(says, launch.Reason, "no exit status") {
		if !strings.Contains(message, want) {
			t.Errorf("%s: %q doesn't say %q", name, message, want)
		}
	}

	shownAs.Format = cli.ModeJSON

	if err = result.Show(shownAs, launch); strings.Contains(out.String(), "afakt-next secret") {
		t.Errorf("%s: %v, out %q", name, err, out.String())
	}
}
