// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// played makes a copy of this test stand for the program that tryProgram runs.
const played = "INSTALLATION_TEST_PLAYED"

// A copy never runs the tests again. The tests set the variable for themselves
// too, so a copy that wrongly gets their environment also ends here.
func TestMain(m *testing.M) {
	role, copied := os.LookupEnv(played)
	_, trial := os.LookupEnv(onTrial)
	_, presentTrial := os.LookupEnv(presentOnTrial)
	// The fuzzer's workers are copies too, but they have to run the fuzz test.
	worker := slices.Contains(os.Args, "-test.fuzzworker")

	if (copied || trial || presentTrial) && !worker {
		play(role)
	}

	err := os.Setenv(played, "tests")
	if err != nil {
		os.Exit(1)
	}

	os.Exit(m.Run())
}

// play ends the process.
func play(role string) {
	switch role {
	case "answers":
		_, _ = os.Stdout.WriteString(
			os.Getenv(onTrial) + "," + os.Getenv(presentOnTrial) + ":" +
				strings.Join(os.Args[1:], ","),
		)
		_, _ = os.Stderr.WriteString("a warning")

		os.Exit(0)
	case "fails":
		_, _ = os.Stdout.WriteString("some output")
		_, _ = os.Stderr.WriteString("no such option\n\x1b" + strings.Repeat("x", 300))
	case "tries another":
		// The second program would answer.
		_, err := tryProgram(context.Background(), []string{played + "=answers"}, os.Args[0])
		if errors.Is(err, errOnTrial) {
			_, _ = os.Stderr.WriteString("refused")
		}
	case "tries present":
		if os.Unsetenv(onTrial) != nil || os.Setenv(presentOnTrial, "1") != nil {
			os.Exit(2)
		}

		_, err := tryProgram(context.Background(), []string{played + "=answers"}, os.Args[0])
		if errors.Is(err, errOnTrial) {
			_, _ = os.Stderr.WriteString("refused")
		}
	case "hangs":
		time.Sleep(time.Hour) // An empty select would end at once.
	}

	os.Exit(1)
}

func TestTryProgram(t *testing.T) {
	t.Parallel()

	if onTrial != "AFAKTUP_NEXT_TRIAL" || presentOnTrial != "AFAKTUP_TRIAL" {
		t.Fatalf("trial guards = %q, %q; want AFAKTUP_NEXT_TRIAL, AFAKTUP_TRIAL",
			onTrial, presentOnTrial)
	}

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	for role, want := range map[string]struct{ out, reason string }{
		"answers":       {"1,1:--version,v1", ""},
		"fails":         {"some output", `"no such option\n\x1b` + strings.Repeat("x", 184) + `"`},
		"tries another": {"", "refused"},
		"tries present": {"", "refused"},
		"unknown":       {"", "exit status 1"},
	} {
		out, err := tryProgram(t.Context(), []string{played + "=" + role}, self, "--version", "v1")

		_, failed := errors.AsType[*exec.ExitError](err)
		if out != want.out || failed != (want.reason != "") ||
			failed && !strings.Contains(err.Error(), want.reason) {
			t.Errorf("%s: %q, %v", role, out, err)
		}
	}
}

func TestTryProgramThatCannotStart(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "missing")

	// The reason after the path is different on Windows.
	_, err := tryProgram(t.Context(), nil, path)
	if err == nil || !strings.HasPrefix(err.Error(), "try "+path+": ") {
		t.Errorf("a program that can't start: %v", err)
	}
}

// A real program's wait doesn't move the clock of synctest, so this checks the
// deadline that tryProgram gives its program.
func TestTrialContextEndsAfterAMinute(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := trialContext(t.Context())
		defer cancel()

		deadline, limited := ctx.Deadline()
		if !limited || time.Until(deadline) != time.Minute {
			t.Errorf("a trial ends after %s, with a limit: %t", time.Until(deadline), limited)
		}
	})
}

// The caller's shorter deadline stands for tryProgram's own. It needs a real program, so
// it takes real time.
func TestTryEndsProgram(t *testing.T) {
	t.Parallel()

	self, selfErr := os.Executable()

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	_, err := tryProgram(ctx, []string{played + "=hangs"}, self)

	_, ran := errors.AsType[*exec.ExitError](err)
	if selfErr != nil || !ran || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a program that hangs: %v, %v", err, selfErr)
	}
}
