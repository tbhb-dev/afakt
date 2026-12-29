// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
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

// TestMain is also the server that the restart tests run in a process of its own. It
// writes its address and runs until its input ends.
func TestMain(m *testing.M) {
	folder := os.Getenv(serverFolder)
	if folder == "" {
		os.Exit(m.Run())
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	run, err := temporalserver.Open(context.Background(), "", "", "test", folder, log)
	if err != nil {
		panic(err)
	}

	_, _ = os.Stdout.WriteString("serving " + run.Address() + " " + run.Namespace() + "\n")
	_, _ = io.Copy(io.Discard, os.Stdin)

	run.Stop()
	os.Exit(0)
}

type process struct {
	command            *exec.Cmd
	input              io.Closer
	log                *strings.Builder
	address, namespace string
}

func serve(t *testing.T, folder string) process {
	t.Helper()

	var (
		log     strings.Builder
		serving string
		found   bool
	)

	//nolint:gosec // This test's own program.
	command := exec.CommandContext(t.Context(), os.Args[0])

	command.Env = append(os.Environ(), serverFolder+"="+folder)
	command.Stderr = &log

	input, err := command.StdinPipe()
	requireOK(t, err)
	output, err := command.StdoutPipe()
	requireOK(t, err)
	requireOK(t, command.Start())
	t.Cleanup(func() { _ = command.Process.Kill() })

	for lines := bufio.NewScanner(output); !found && lines.Scan(); {
		serving, found = strings.CutPrefix(lines.Text(), "serving ")
	}

	if !found {
		t.Fatalf("the server ended: %v\n%s", command.Wait(), &log)
	}

	address, namespace, _ := strings.Cut(serving, " ")

	return process{command, input, &log, address, namespace}
}

// stop ends the server in the way that asks it to, and kill in the way that doesn't.
func (p process) stop(t *testing.T) {
	t.Helper()
	requireOK(t, p.input.Close())

	err := p.command.Wait()
	if err != nil {
		t.Fatalf("the server ended: %v\n%s", err, p.log)
	}
}

func (p process) kill(t *testing.T) {
	t.Helper()
	requireOK(t, p.command.Process.Kill()) // SIGKILL, and the hard end on Windows.
	_ = p.command.Wait()
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// dataFolder returns a folder whose name has what a URI would read as something else.
func dataFolder(t *testing.T) string {
	t.Helper()

	name := "Application Support #1 100%25"
	if runtime.GOOS != "windows" {
		name += " a?mode=memory"
	}

	folder := filepath.Join(t.TempDir(), name)
	requireOK(t, os.Mkdir(folder, 0o700))

	return folder
}

// launcher stands in for the workflow of a launch. With the prompt "wait", it sleeps on a
// timer of Temporal first.
func launcher(ctx workflow.Context, launch agent.Launch) (agent.Result, error) {
	var (
		result agent.Result
		err    error
	)

	result.LaunchID, result.Stdout, result.Outcome = launch.LaunchID, launch.Prompt, agent.Succeeded
	if launch.Prompt == "wait" {
		err = workflow.Sleep(ctx, 3*time.Second)
	}

	return result, errors.Join(err)
}

// startWorker connects one worker, which the test never starts again.
func startWorker(t *testing.T, server process) temporalserver.AgentStarter {
	t.Helper()

	var opts client.Options

	opts.HostPort, opts.Namespace = server.address, server.namespace
	opts.Logger = sdklog.NewStructuredLogger(slog.New(slog.DiscardHandler))

	conn, err := client.DialContext(t.Context(), opts)
	if err != nil || conn == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	t.Cleanup(conn.Close)

	var options worker.Options

	var named workflow.RegisterOptions

	named.Name = "AgentLauncher"

	polls := worker.New(conn, "agents/restart", options)
	polls.RegisterWorkflowWithOptions(launcher, named)
	requireOK(t, polls.Start())
	t.Cleanup(polls.Stop)

	return temporalserver.AgentStarter{Client: conn}
}

// launch starts one and returns its ID, which is also its prompt.
func launch(ctx context.Context, t *testing.T, starter temporalserver.AgentStarter, prompt string) {
	t.Helper()

	var job agent.Launch

	job.LaunchID, job.Prompt, job.Worker, job.TimeLimitSeconds = prompt, prompt, "restart", 60
	requireOK(t, starter.Start(ctx, job))
}

// Liveness and safety: a job that waits on a timer finishes after the server stops or is
// killed and starts again. A finished one keeps its result, the address stays, and the
// worker goes on.
func TestRestart(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(process, *testing.T){
		"stop": process.stop, "kill": process.kill,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
			defer cancel()

			folder, began := dataFolder(t), time.Now()
			first := serve(t, folder)
			t.Logf("the first start took %v", time.Since(began).Round(time.Millisecond))

			starter := startWorker(t, first)

			launch(ctx, t, starter, "finished")
			before, err := starter.Result(ctx, "finished")
			requireOK(t, err)
			launch(ctx, t, starter, "wait")
			awaitTimer(ctx, t, starter.Client, "agent-launch/wait")
			checkPrivate(t, folder)

			began = time.Now()

			end(first, t)
			t.Logf("the end took %v", time.Since(began).Round(time.Millisecond))

			began = time.Now()
			second := serve(t, folder)
			t.Logf("the second start took %v", time.Since(began).Round(time.Millisecond))

			if second.address != first.address || second.namespace != first.namespace {
				t.Fatalf("the server is now at %s in %s, not %s in %s\n%s", second.address,
					second.namespace, first.address, first.namespace, second.log)
			}

			began = time.Now()

			for _, id := range []string{"wait", "finished"} {
				got, err := starter.Result(ctx, id)
				requireOK(t, err)

				if got.Stdout != id || id == "finished" && !reflect.DeepEqual(got, before) {
					t.Errorf("%s has the result %+v", id, got)
				}
			}

			t.Logf("both results after %v", time.Since(began).Round(time.Millisecond))
			second.stop(t)
		})
	}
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

	files, err := os.ReadDir(folder)
	requireOK(t, err)

	var names []string

	for _, file := range files {
		info, err := file.Info()
		if os.IsNotExist(err) {
			continue // A journal that SQLite just removed.
		}

		if err != nil || info == nil {
			panic(err) // The analyzer needs a terminating path.
		}

		names = append(names, file.Name())

		if runtime.GOOS != "windows" && info.Mode().Perm() != fs.FileMode(0o600) {
			t.Errorf("%s has the mode %v", file.Name(), info.Mode())
		}
	}

	if len(names) < 2 || names[0] != "temporal.db" {
		t.Errorf("the folder has %q", names)
	}
}

// Another program with the port doesn't keep the server from starting. It takes a new
// one, says that workers have to restart, and keeps that one.
func TestRestartWithTakenPort(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	folder := dataFolder(t)
	first := serve(t, folder)
	first.stop(t)

	var tcp net.ListenConfig

	other, err := tcp.Listen(ctx, "tcp", first.address)
	if err != nil || other == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	second := serve(t, folder)
	second.stop(t)
	requireOK(t, other.Close())

	if second.address == first.address {
		t.Fatal("the server has the taken port")
	}

	if log := second.log.String(); !strings.Contains(log, "level=WARN") ||
		!strings.Contains(log, "Restart the workers") {
		t.Errorf("the log doesn't say to restart the workers:\n%s", log)
	}

	third := serve(t, folder)
	third.stop(t)

	if third.address != second.address || strings.Contains(third.log.String(), "WARN") {
		t.Errorf("got %s after %s\n%s", third.address, second.address, third.log)
	}
}
