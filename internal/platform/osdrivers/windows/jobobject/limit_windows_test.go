// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package jobobject_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/windows/jobobject"
)

const (
	helperEnv = "AFAKT_TEST_JOB_HELPER"
	// limit is far above what an idle Go program commits.
	limit = 256 << 20
)

// The helper takes memory in this variable, so that the compiler keeps it.
var taken [][]byte

func TestMain(m *testing.M) {
	mode := os.Getenv(helperEnv)
	if mode == "" {
		os.Exit(m.Run())
	}

	// Wait until the test has put this process into its job.
	line := bufio.NewReader(os.Stdin)
	_, _ = line.ReadString('\n')

	if mode == "breakaway" {
		allowed, err := jobobject.CurrentAllowsBreakaway()
		if err != nil {
			_, _ = fmt.Fprintln(os.Stdout, err)

			os.Exit(1)
		}

		_, _ = fmt.Fprintln(os.Stdout, allowed)

		os.Exit(0)
	}

	if mode == "greedy" {
		for range 2 * limit / (16 << 20) {
			taken = append(taken, make([]byte, 16<<20))
		}
	}

	_, _ = os.Stdout.WriteString("still here\n")
	_, _ = io.Copy(
		io.Discard,
		line,
	) // Until the test closes the input, or the job ends this process.

	os.Exit(0)
}

// helper starts this program again in a job with limits, and lets it go on.
func helper(
	t *testing.T,
	mode string,
	job *jobobject.Limited,
) (*exec.Cmd, io.WriteCloser, *bufio.Reader) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 30*time.Second)
	t.Cleanup(cancel)

	self, err := os.Executable()
	check(t, err)

	cmd := exec.CommandContext(ctx, self)
	cmd.Env = append(os.Environ(), helperEnv+"="+mode)

	input, err := cmd.StdinPipe()
	check(t, err)

	output, err := cmd.StdoutPipe()
	check(t, err)
	check(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	check(t, job.Add(cmd.Process))

	_, err = io.WriteString(input, "go\n")
	check(t, err)

	return cmd, input, bufio.NewReader(output)
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func TestCurrentAllowsBreakaway(t *testing.T) {
	t.Parallel()

	var limits jobobject.Limits

	job, err := jobobject.NewLimited(limits)
	check(t, err)
	t.Cleanup(func() { check(t, job.Close()) })

	cmd, input, output := helper(t, "breakaway", job)
	if input == nil {
		t.Fatal("the helper didn't open its input pipe")

		return
	}

	check(t, input.Close())

	line, err := output.ReadString('\n')
	check(t, err)

	if got := strings.TrimSpace(line); got != "false" {
		t.Errorf("CurrentAllowsBreakaway in a restrictive job = %q, want false", got)
	}

	check(t, cmd.Wait())
}

// Safety: a process that asks for more memory than its job allows is told about, so that someone can end it.
func TestExceededTellsOfMoreMemory(t *testing.T) {
	t.Parallel()

	job, err := jobobject.NewLimited(jobobject.Limits{Memory: limit, Processes: 1})
	if err != nil || job == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { check(t, job.Close()) })

	helper(t, "greedy", job)

	select {
	case <-job.Exceeded():
	case <-time.After(20 * time.Second):
		t.Fatal("the job didn't say that the process went over its limit")
	}
}

// Safety: closing the last handle of a job ends what's in it, which is what Windows does when the owner dies.
func TestCloseEndsTheProcess(t *testing.T) {
	t.Parallel()

	job, err := jobobject.NewLimited(jobobject.Limits{Memory: limit, Processes: 1})
	if err != nil || job == nil {
		t.Fatal(err)

		return
	}

	cmd, _, output := helper(t, "idle", job)

	line, err := output.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "still here" {
		t.Fatal("the helper didn't run in the job:", line, err)
	}

	select {
	case <-job.Exceeded():
		t.Fatal("an idle process went over the limit")
	default:
	}

	check(t, job.Close())
	check(t, job.Close()) // A second call changes nothing.

	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()

	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the process outlived its job")
	}
}
