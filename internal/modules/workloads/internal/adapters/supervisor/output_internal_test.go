// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const chunk = 32 << 10

// bulkLimit bounds a boot that moves more than 64 MiB of output. Under the race
// detector, that took up to 15 s with 8 copies of these tests at once.
const bulkLimit = time.Minute

// testOutput is the main task's output: left pieces on stdout and then on
// stderr, each after pause. If hangs, it doesn't end.
type testOutput struct {
	stdout, stderr int
	missed         uint64
	pause          time.Duration
	hangs          bool
}

func (o *testOutput) Missed() uint64 { return o.missed }
func (*testOutput) Close()           {}

func (o *testOutput) Read(ctx context.Context, data []byte) (workloads.GuestStream, int, error) {
	stream, left, hung := workloads.GuestStdout, &o.stdout, (<-chan time.Time)(nil)
	if *left == 0 {
		stream, left = workloads.GuestStderr, &o.stderr
	}

	switch {
	case *left > 0:
		hung = time.After(o.pause)
	case !o.hangs:
		return 0, 0, io.EOF
	}

	select {
	case <-hung:
	case <-ctx.Done():
		return 0, 0, fmt.Errorf("read the test output: %w", context.Cause(ctx))
	}

	*left--

	return stream, copy(data, bytes.Repeat([]byte{'x'}, chunk)), nil
}

type testProcess struct {
	workloads.GuestProcess

	exited <-chan struct{}
	input  *testInput
}

func (p testProcess) Write(data []byte) (int, error) { return p.input.write(data) }

func (p testProcess) CloseWrite() error {
	p.input.end()

	return nil
}

func (p testProcess) ExitCode(ctx context.Context) (*int, error) {
	select {
	case <-p.exited:
		return new(0), nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for the test exit: %w", context.Cause(ctx))
	}
}

// atExit is what the supervisor had kept when it reported the exit.
type atExit struct{ stdout, stderr int64 }

// outputRun is one boot whose command has this output.
type outputRun struct {
	fixture *world
	session *session
	reports chan atExit
	dir     string
}

func runOutput(t *testing.T, output *testOutput, limit time.Duration) (context.Context, outputRun) {
	t.Helper()

	_, fixture := newWorld(t, realProxy)
	ctx, cancel := context.WithTimeout(t.Context(), max(limit, testLimit))
	t.Cleanup(cancel)

	dir := t.TempDir()
	fixture.guest.output = output
	fixture.supervisor.OutputDir, fixture.supervisor.DrainLimit = dir, limit

	instance := fixture.instance(ctx, http.StatusOK)
	reports := make(chan atExit, 1)
	instance.Exited = func(int) {
		reports <- atExit{stdout: size(dir, stdoutFile), stderr: size(dir, stderrFile)}
	}

	got, err := fixture.supervisor.Supervise(ctx, instance)
	if err != nil || got == nil {
		var absent outputRun

		t.Fatal(err)

		return ctx, absent
	}

	t.Cleanup(got.Close)

	booted, ok := got.(*session)
	if !ok {
		t.Fatal("unexpected session type")
	}

	return ctx, outputRun{fixture: fixture, session: booted, reports: reports, dir: dir}
}

func size(dir, name string) int64 {
	info, err := os.Stat(filepath.Join(dir, name))
	if err != nil {
		return -1
	}

	return info.Size()
}

func (run outputRun) log(t *testing.T) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(run.fixture.dir, "proxy.log"))
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

// Safety: the exit isn't reported, which stops the VM, while output still arrives.
func TestExitWaitsForSlowOutput(t *testing.T) {
	t.Parallel()

	ctx, run := runOutput(t, &testOutput{
		stdout: 8, stderr: 4, missed: 0, pause: 50 * time.Millisecond, hangs: false,
	}, 0)
	close(run.fixture.guest.exited)

	got := receive(ctx, t, run.reports)
	if want := (atExit{stdout: 8 * chunk, stderr: 4 * chunk}); got == nil || *got != want {
		t.Errorf("kept at the exit: %+v, want %+v", got, want)
	}

	if log := run.log(t); strings.Contains(log, "incomplete") {
		t.Errorf("whole output was logged as incomplete: %q", log)
	}
}

// Liveness: a stream that never ends doesn't hold the exit past the limit.
func TestExitGivesUpOutputThatHangs(t *testing.T) {
	t.Parallel()

	const limit = time.Second

	ctx, run := runOutput(t, &testOutput{
		stdout: 1, stderr: 0, missed: 0, pause: 0, hangs: true,
	}, limit)
	exited := time.Now()

	close(run.fixture.guest.exited)

	got := receive(ctx, t, run.reports)
	if want := (atExit{stdout: chunk, stderr: 0}); got == nil || *got != want {
		t.Errorf("kept at the exit: %+v, want %+v", got, want)
	}

	if waited := time.Since(exited); waited < limit {
		t.Errorf("the exit was reported after %s, before the limit", waited)
	}

	receive(ctx, t, run.session.MainOutputDone())

	if log := run.log(t); strings.Count(log, "didn't end within 1s") != 1 {
		t.Errorf("log: %q", log)
	}
}

// Safety: lost output leaves one line for each way that it got lost.
func TestLostOutputIsLogged(t *testing.T) {
	t.Parallel()

	const over = keptOutput/chunk + 2

	ctx, run := runOutput(t, &testOutput{
		stdout: over, stderr: 1, missed: 7, pause: 0, hangs: false,
	}, bulkLimit)
	close(run.fixture.guest.exited) // The output ends with the exit.
	receive(ctx, t, run.session.MainOutputDone())

	if kept := size(run.dir, stdoutFile); kept != keptOutput {
		t.Errorf("kept %d bytes of stdout, want %d", kept, keptOutput)
	}

	log := run.log(t)
	for _, line := range []string{"the guest dropped some of it", "cut at 64 MiB"} {
		if strings.Count(log, line) != 1 {
			t.Errorf("want one line with %q in the log: %q", line, log)
		}
	}
}

// Safety: output that breaks off with the proxy leaves a line in the log, and what came before it stays.
func TestOutputThatBreaksOffIsLogged(t *testing.T) {
	t.Parallel()

	ctx, run := runOutput(t, &testOutput{
		stdout: 1, stderr: 0, missed: 0, pause: 0, hangs: true,
	}, testLimit)

	for size(run.dir, stdoutFile) != chunk && ctx.Err() == nil {
		time.Sleep(10 * time.Millisecond)
	}

	err := run.session.proxy.process.Kill()
	if err != nil {
		t.Fatal(err)
	}

	receive(ctx, t, run.session.Ended())

	if log := run.log(t); strings.Count(log, "it broke off before its end") != 1 ||
		size(run.dir, stdoutFile) != chunk {
		t.Errorf("log: %q", log)
	}
}
