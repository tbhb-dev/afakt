// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalworker_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/workflow"

	"go.tbhb.dev/afakt/internal/platform/temporalserver"
	"go.tbhb.dev/afakt/internal/platform/temporalworker"
)

// waiter is an activity that runs until its context ends.
type waiter struct{ running, returned chan struct{} }

func (w waiter) Wait(ctx context.Context) error {
	activity.RecordHeartbeat(ctx)

	w.running <- struct{}{}

	<-ctx.Done()
	close(w.returned)

	return fmt.Errorf("the wait ended: %w", context.Cause(ctx))
}

func waitingWorkflow(ctx workflow.Context) error {
	var (
		options    workflow.ActivityOptions
		registered waiter
	)

	options.StartToCloseTimeout = time.Minute

	ctx = workflow.WithActivityOptions(ctx, options)

	err := workflow.ExecuteActivity(ctx, registered.Wait).Get(ctx, nil)
	if err != nil {
		return fmt.Errorf("wait: %w", err)
	}

	return nil
}

func startTemporal(t *testing.T) *temporalserver.Server {
	t.Helper()

	started, err := temporalserver.Start(
		t.Context(), "test", t.TempDir(), slog.New(slog.DiscardHandler),
	)
	if err != nil || started == nil {
		t.Fatalf("start Temporal: %v", err)

		return new(temporalserver.Server)
	}

	t.Cleanup(started.Stop)

	return started
}

func TestRunTakesWorkAndCancelsItAtTheStop(t *testing.T) {
	t.Parallel()

	service := startTemporal(t)
	work := waiter{running: make(chan struct{}, 1), returned: make(chan struct{})}

	polling := temporalworker.New(service.Client, "test")
	polling.RegisterWorkflow(waitingWorkflow)
	polling.RegisterActivity(work.Wait)

	err := polling.Start()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	ran := make(chan error, 1)

	go func() { ran <- polling.Run(ctx) }()

	var options client.StartWorkflowOptions

	options.TaskQueue = "afakt-server"

	_, err = service.Client.ExecuteWorkflow(t.Context(), options, waitingWorkflow)
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-work.running:
	case <-time.After(30 * time.Second):
		t.Fatal("the worker didn't run the activity")
	}

	cancel()

	err = <-ran
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}

	// The stop has waited for the activity, so it's over already.
	select {
	case <-work.returned:
	default:
		t.Error("Run() returned before the activity")
	}

	polling.Stop() // A second stop does nothing.
}

func TestStartWithoutItsNamespace(t *testing.T) {
	t.Parallel()

	service := startTemporal(t)

	var options client.Options

	options.HostPort, options.Namespace = service.GetFrontendHostPort(), "nobody-made-it"

	conn, err := client.DialContext(t.Context(), options)
	if err != nil || conn == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(conn.Close)

	err = temporalworker.New(conn, "test").Start()
	if err == nil || errors.Is(err, context.Canceled) {
		t.Errorf("Start() = %v, want the missing namespace", err)
	}
}
