// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	sdklog "go.temporal.io/sdk/log"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/domain/agent"
)

const serverFolder = "AFAKT_TEST_TEMPORAL_FOLDER"

// TestMain is also the server that the restart test runs in a process of its own. It
// writes its address and runs until its input ends.
func TestMain(m *testing.M) {
	folder := os.Getenv(serverFolder)
	if folder == "" {
		os.Exit(m.Run())
	}

	// A stop that came before the start doesn't fail it.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	run, err := temporalserver.Open(ctx, "", "", "test", folder, log)
	if err != nil {
		panic(err)
	}

	_, _ = os.Stdout.WriteString("serving " + run.Address() + "\n")
	_, _ = io.Copy(io.Discard, os.Stdin)

	run.Stop()
	os.Exit(0)
}

type serverProcess struct {
	command *exec.Cmd
	input   io.Closer
	log     *strings.Builder
	address string
}

func serve(t *testing.T, folder string) serverProcess {
	t.Helper()

	var (
		log     strings.Builder
		address string
		found   bool
	)

	// Not exec.Command, which the linter refuses for a path in a variable.
	command := new(exec.Cmd)
	command.Path = os.Args[0]

	command.Env = append(os.Environ(), serverFolder+"="+folder)
	command.Stderr = &log

	input, err := command.StdinPipe()
	requireOK(t, err)
	output, err := command.StdoutPipe()
	requireOK(t, err)
	requireOK(t, command.Start())
	t.Cleanup(func() { _ = command.Process.Kill() })

	for lines := bufio.NewScanner(output); !found && lines.Scan(); {
		address, found = strings.CutPrefix(lines.Text(), "serving ")
	}

	if !found {
		t.Fatalf("the server ended: %v\n%s", command.Wait(), &log)
	}

	return serverProcess{command, input, &log, address}
}

// stop asks the server to stop, and waits until its process has ended.
func (p serverProcess) stop(t *testing.T) {
	t.Helper()
	requireOK(t, p.input.Close())

	err := p.command.Wait()
	if err != nil {
		t.Fatalf("the server ended: %v\n%s", err, p.log)
	}
}

// kill ends the server's process where it is, with SIGKILL or what Windows has instead.
func (p serverProcess) kill(t *testing.T) {
	t.Helper()
	requireOK(t, p.command.Process.Kill())
	_ = p.command.Wait() // It reports the kill.
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// sleeper stands in for the workflow of a launch, and waits on a timer of Temporal.
func sleeper(ctx workflow.Context, launch agent.Launch) (agent.Result, error) {
	var result agent.Result

	result.LaunchID, result.Outcome = launch.LaunchID, agent.Succeeded
	err := workflow.Sleep(ctx, 5*time.Second)

	return result, errors.Join(err)
}

// startWorker connects a worker to the server. It returns what starts launches there,
// and what ends both.
func startWorker(
	ctx context.Context, t *testing.T, address string,
) (temporalserver.AgentStarter, func()) {
	t.Helper()

	var opts client.Options

	opts.HostPort, opts.Namespace = address, "afakt"
	opts.Logger = sdklog.NewStructuredLogger(slog.New(slog.DiscardHandler))

	conn, err := client.DialContext(ctx, opts)
	if err != nil || conn == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	var options worker.Options

	var named workflow.RegisterOptions

	named.Name = "AgentLauncher"

	polls := worker.New(conn, "agents/restart", options)
	polls.RegisterWorkflowWithOptions(sleeper, named)
	requireOK(t, polls.Start())

	return temporalserver.AgentStarter{Client: conn}, func() { polls.Stop(); conn.Close() }
}

// Liveness: a job that waits on a timer finishes after the server stops, or gets killed,
// and starts again with the same folder and address.
func TestRestart(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(serverProcess, *testing.T){
		"stopped": serverProcess.stop, "killed": serverProcess.kill,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkRestart(t, end)
		})
	}
}

// checkRestart ends the server with stop in the middle of a job.
func checkRestart(t *testing.T, stop func(serverProcess, *testing.T)) {
	t.Helper()

	const job, workflowID = "waits", "agent-launch/waits"

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	// The folder's name has what a URI would read as something else.
	folder := filepath.Join(t.TempDir(), "Application Support #1 100%25 a?mode=memory")
	requireOK(t, os.Mkdir(folder, 0o700))

	first := serve(t, folder)
	starter, end := startWorker(ctx, t, first.address)

	var launch agent.Launch

	launch.LaunchID, launch.Worker, launch.TimeLimitSeconds = job, "restart", 60
	requireOK(t, starter.Start(ctx, launch))
	awaitTimer(ctx, t, starter.Client, workflowID)
	checkPrivate(t, folder)
	stop(first, t)
	end()

	second := serve(t, folder)
	if second.address != first.address {
		t.Fatalf("the server moved from %s to %s\n%s", first.address, second.address, second.log)
	}

	starter, end = startWorker(ctx, t, second.address)
	defer end()

	var result agent.Result

	requireOK(t, starter.Client.GetWorkflow(ctx, workflowID, "").Get(ctx, &result))

	if result.LaunchID != job {
		t.Errorf("the job has the result %+v", result)
	}

	second.stop(t)
}

// awaitTimer waits until the workflow has started its timer, so it's in the middle.
func awaitTimer(ctx context.Context, t *testing.T, conn client.Client, id string) {
	t.Helper()

	for {
		events := conn.GetWorkflowHistory(ctx, id, "", false,
			enums.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
		for events.HasNext() {
			event, err := events.Next()
			requireOK(t, err)

			if event.GetEventType() == enums.EVENT_TYPE_TIMER_STARTED {
				return
			}
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// checkPrivate looks at the files of the history, which only this account may read.
func checkPrivate(t *testing.T, folder string) {
	t.Helper()

	for _, name := range []string{"builtin-temporal.db", "builtin-temporal.port"} {
		info, err := os.Stat(filepath.Join(folder, name))
		if err != nil || info == nil {
			panic(err) // The analyzer needs a terminating path.
		}

		if info.Mode().Perm() != 0o600 {
			t.Errorf("%s has the mode %v", name, info.Mode())
		}
	}
}
