// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package worker

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/support/process"
)

// TestWorkerProcess is the worker that the other tests here start and signal.
// Its signals arrive as cmd/afakt takes them.
func TestWorkerProcess(t *testing.T) { //nolint:paralleltest // It is the child.
	address := os.Getenv("AFAKT_TEST_TEMPORAL")
	if address == "" {
		t.Skip("runs only as a child process")
	}

	limit, err := time.ParseDuration(os.Getenv("AFAKT_TEST_LIMIT"))
	if err != nil {
		t.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var cfg config.Config

	cfg.TemporalAddress, cfg.TemporalNamespace = address, os.Getenv("AFAKT_TEST_NAMESPACE")
	work := testJobs(first, limit, func() { os.Exit(3) })

	err = run(ctx, slog.New(slog.NewJSONHandler(os.Stderr, nil)), cfg, work)
	if err != nil {
		t.Fatal(err)
	}
}

type child struct {
	command *exec.Cmd
	ended   chan error
}

func startWorker(t *testing.T, temporal harness, limit time.Duration) child {
	t.Helper()

	// #nosec G204 G702 -- This test binary.
	command := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestWorkerProcess$")

	command.Env = append(os.Environ(),
		"AFAKT_LINK_ADDRESS=",
		"AFAKT_TEST_LIMIT="+limit.String(),
		"AFAKT_TEST_TEMPORAL="+temporal.cfg.TemporalAddress,
		"AFAKT_TEST_NAMESPACE="+temporal.cfg.TemporalNamespace,
	)
	command.Stderr = os.Stderr

	err := command.Start()
	if err != nil {
		t.Fatal(err)
	}

	ended := make(chan error, 1)

	go func() { ended <- command.Wait() }()

	return child{command: command, ended: ended}
}

func (c child) terminate(t *testing.T) {
	t.Helper()

	err := process.Terminate(c.command.Process)
	if err != nil {
		t.Fatal(err)
	}
}

// exit returns how the worker ended, and fails if that takes longer than within.
func (c child) exit(t *testing.T, within time.Duration) error {
	t.Helper()

	select {
	case err := <-c.ended:
		return err
	case <-time.After(within):
		t.Fatalf("the worker ran for more than %s", within)

		return nil
	}
}

func TestProcessFinishesAndRetries(t *testing.T) {
	t.Parallel()

	temporal := newHarness(t)
	worker := startWorker(t, temporal, 8*time.Second)

	temporal.checkStop(t, func() { worker.terminate(t) }, func() {
		err := worker.exit(t, 20*time.Second)
		if err != nil {
			t.Fatal(err)
		}
	})
}

// A job that ignores its cancel holds a stopping worker until the limit and the
// time to unwind are over, or until a second signal.
func TestProcessEndsWithStuckJob(t *testing.T) {
	t.Parallel()

	for want, limit := range map[string]time.Duration{
		"exit status 3": time.Second, "signal: terminated": time.Hour,
	} {
		t.Run(want, func(t *testing.T) {
			t.Parallel()

			temporal := newHarness(t)
			worker := startWorker(t, temporal, limit)
			temporal.started(t, temporal.submit(t, stuck))
			worker.terminate(t)

			if limit == time.Hour {
				// ast-grep-ignore: go-testing-024 -- The signal's handler reports nothing.
				time.Sleep(time.Second)
				worker.terminate(t)
			}

			err := worker.exit(t, 15*time.Second)
			if err == nil || err.Error() != want {
				t.Fatalf("exit: %v", err)
			}
		})
	}
}
