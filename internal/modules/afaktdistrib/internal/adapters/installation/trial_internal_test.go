// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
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

// Plays says what a copy of this test does as a program of a release. It's in a
// file beside the copy, at the copy's path with .plays at the end.
type Plays struct {
	Args    string `json:"args"`    // Other arguments end it with status 2.
	Stdout  string `json:"stdout"`  // What it writes.
	Stderr  string `json:"stderr"`  // What it writes there.
	Saved   string `json:"saved"`   // It spoils the copy of the state whose path ends like this.
	Lingers string `json:"lingers"` // It starts this program, which keeps the output open.
	Killed  bool   `json:"killed"`  // It kills itself.
	Exit    int    `json:"exit"`
}

// A copy never runs the tests again. The tests set the variable for themselves
// too, so a copy that wrongly gets their environment also ends here.
func TestMain(m *testing.M) {
	role, copied := os.LookupEnv(played)
	// It ends by itself, after the trial has stopped waiting for its output.
	if role == "lingers" {
		time.Sleep(2 * time.Second)
		os.Exit(0)
	}

	_, trial := os.LookupEnv(onTrial)
	_, presentTrial := os.LookupEnv(presentOnTrial)
	// The fuzzer's workers are copies too, but they have to run the fuzz test.
	worker := slices.Contains(os.Args, "-test.fuzzworker")

	if (copied || trial || presentTrial) && !worker {
		playBeside()
		play(role)
	}

	err := os.Setenv(played, "tests")
	if err != nil {
		os.Exit(1)
	}

	os.Exit(m.Run())
}

// playBeside ends the process if a file beside this copy says what it does.
func playBeside() {
	self, err := os.Executable()
	if err != nil {
		os.Exit(2)
	}

	content, err := os.ReadFile(filepath.Clean(self + ".plays"))
	if err == nil {
		playFile(content)
	}
}

// playFile ends the process.
func playFile(content []byte) {
	var plays Plays

	err := json.Unmarshal(content, &plays)
	if err != nil || plays.Args != "" && strings.Join(os.Args[1:], " ") != plays.Args {
		os.Exit(2)
	}

	if plays.Saved != "" && !spoil(os.Getenv("HOME"), plays.Saved) {
		os.Exit(2)
	}

	if plays.Lingers != "" {
		linger(plays.Lingers)
	}

	_, _ = os.Stdout.WriteString(plays.Stdout)
	_, _ = os.Stderr.WriteString(plays.Stderr)

	if plays.Killed {
		killSelf()
	}

	os.Exit(plays.Exit)
}

// linger starts the test at path, which keeps this process's output open for a
// while, and then ends by itself.
func linger(path string) {
	command := exec.CommandContext(context.Background(), path)
	command.Env, command.Stdout = []string{played + "=lingers"}, os.Stdout

	if command.Start() != nil {
		os.Exit(2)
	}
}

func killSelf() {
	self, err := os.FindProcess(os.Getpid())
	if err == nil && self.Kill() == nil {
		time.Sleep(time.Hour)
	}

	os.Exit(2)
}

// spoil overwrites the copy of the saved state below home whose path ends in
// suffix, and reports whether it found one with what was saved.
func spoil(home, suffix string) bool {
	root, err := os.OpenRoot(home)
	if err != nil {
		return false
	}

	defer func() { _ = root.Close() }()

	found := false

	err = fs.WalkDir(root.FS(), ".", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, suffix) {
			return err
		}

		content, err := root.ReadFile(path)
		if err == nil && string(content) == "saved" {
			found = true
			err = root.WriteFile(path, []byte("spoiled"), 0o600)
		}

		return err
	})

	return err == nil && found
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
