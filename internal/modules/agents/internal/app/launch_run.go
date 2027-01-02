// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// The size of the virtual machine of a launch.
const (
	launchCPUs   = 4
	launchMemory = "6GiB"
)

// lookPause is how long [Runner.Follow] waits between two looks at an instance.
const lookPause = time.Second

var errNoWorkload = errors.New("the launch has no workload yet")

// Workloads is what agents needs of the module of workloads.
type Workloads interface {
	Patches
	// CreateWorkload creates a workload whose main process reads input on its standard
	// input. A second call with the same request key and input makes no second workload.
	CreateWorkload(
		ctx context.Context, request workloads.CreateWorkloadRequest, input []byte,
	) (workloads.WorkloadRecord, error)
	GetInstance(ctx context.Context, workloadID, instanceID string) (workloads.Instance, error)
	ReadOutput(ctx context.Context, query workloads.OutputQuery) (workloads.OutputSlice, error)
	StopInstance(ctx context.Context, workloadID, instanceID string, grace time.Duration) error
}

// Runner takes a recorded launch to its result. Each of its methods is safe to repeat,
// because it keeps what it has done in the store.
type Runner struct {
	ProjectID string
	Store     Store
	Workloads Workloads
	Records   Records
	Log       *slog.Logger
}

// Create gives a launch its workload. A refusal of the workload ends the launch.
func (r Runner) Create(ctx context.Context, launchID string) error {
	record, open, err := r.unended(ctx, launchID)
	if !open || record.InstanceID != "" {
		return err
	}

	input, err := domain.Input(record.Launch)
	if err != nil {
		return fmt.Errorf("write the launch's input: %w", err)
	}

	created, err := r.Workloads.CreateWorkload(ctx, workloadOf(record.Launch), input)
	reason, message := domain.Refusal(workloadOf(record.Launch).Spec.Containers[0].Image, err)

	switch {
	case reason != "":
		r.Log.WarnContext(ctx, "no workload for an agent launch",
			"launch_id", launchID, "reason", reason) // The error can have the registry's text.

		return r.end(ctx, record, unstarted(launchID, agents.Failed, reason, message), reason)
	case err != nil && !time.Now().Before(record.CreatedAt.Add(agents.TakeLimit)):
		return r.end(ctx, record, unstarted(launchID, agents.TimedOut, domain.NotTaken, ""), "")
	case err != nil:
		return fmt.Errorf("create the launch's workload: %w", err)
	}

	err = r.Store.SetLaunchWorkload(ctx, launchID, created.ID, created.FirstInstanceID)
	if err != nil {
		return fmt.Errorf("record the launch's workload: %w", err)
	}

	return nil
}

// workloadOf is the workload of a launch. Its request key is the launch's ID, and every
// call for one launch returns the same request.
func workloadOf(launch agents.Launch) workloads.CreateWorkloadRequest {
	return workloads.CreateWorkloadRequest{
		ProjectID: "", Name: "", RequestKey: launch.LaunchID,
		// It outlives the waits of the launch, which end it sooner.
		TTL: agents.TakeLimit + launch.Work() + 2*agents.CleanupLimit,
		Spec: workloads.JobSpec{
			Type:      "job",
			Resources: workloads.JobResources{VCPUs: launchCPUs, Memory: launchMemory},
			Containers: []workloads.JobContainer{{
				Name:    "main",
				Image:   workloads.PrivateImage + "@" + launch.ImageDigest,
				Command: domain.Command(launch),
				Stdin:   false,
				// The server stores the input, and sets this to it.
				StdinContent: nil,
			}},
			LLMProfile: launch.LLMProfile, Credentials: nil, Workspace: launch.Workspace,
		},
	}
}

// unstarted is the result of a launch that no workload ran.
func unstarted(launchID string, outcome agents.Outcome, reason, message string) agents.Result {
	return agents.Result{
		LaunchID: launchID, Worker: "", WorkloadID: "", Outcome: outcome, ExitCode: nil,
		Stdout: "", Stderr: "", Reason: reason, Message: message,
	}
}

// Follow watches the instance of a launch's workload until the launch has its result, and
// stops the workload when the launch's time is over. It calls beat while it works.
func (r Runner) Follow(ctx context.Context, launchID string, beat func()) error {
	var outcomeSeen time.Time

	for {
		beat()

		ended, err := r.look(ctx, launchID, &outcomeSeen, beat)
		if ended || err != nil {
			return err
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("follow the launch: %w", ctx.Err())
		case <-time.After(lookPause):
		}
	}
}

// unended reads a launch, and says whether it has yet to get its result. A launch that
// isn't there needs nothing more.
func (r Runner) unended(
	ctx context.Context, launchID string,
) (agents.LaunchRecord, bool, error) {
	record, err := r.Store.GetLaunch(ctx, r.ProjectID, launchID)

	switch {
	case errors.Is(err, agents.ErrLaunchNotFound):
		return record, false, nil
	case err != nil:
		return record, false, fmt.Errorf("read the launch: %w", err)
	default:
		return record, !record.Ended(), nil
	}
}

// look does what's due for a launch now, and says whether the launch has ended.
func (r Runner) look(
	ctx context.Context, launchID string, outcomeSeen *time.Time, beat func(),
) (bool, error) {
	record, open, err := r.unended(ctx, launchID)
	if !open {
		return err == nil, err
	}

	if record.InstanceID == "" {
		return false, errNoWorkload
	}

	instance, err := r.Workloads.GetInstance(ctx, record.WorkloadID, record.InstanceID)
	if errors.Is(err, workloads.ErrWorkloadNotFound) {
		return r.lose(ctx, record)
	}

	if err != nil {
		return false, fmt.Errorf("read the launch's instance: %w", err)
	}

	now := time.Now()
	if instance.Outcome != "" && outcomeSeen.IsZero() {
		*outcomeSeen = now
	}

	switch domain.Next(record, instance, *outcomeSeen, now) {
	case domain.Stop:
		return false, r.stop(ctx, record)
	case domain.Finish:
		return r.finish(ctx, record, instance, beat)
	case domain.Wait:
	}

	return false, nil
}

// lose ends a launch whose workload the server no longer has.
func (r Runner) lose(ctx context.Context, record agents.LaunchRecord) (bool, error) {
	lost := unstarted(
		record.Launch.LaunchID, agents.Lost, domain.ExitUnknown+domain.MayStillRun, "",
	)
	lost.WorkloadID = record.WorkloadID
	err := r.end(ctx, record, lost, "")

	return err == nil, err
}

func (r Runner) stop(ctx context.Context, record agents.LaunchRecord) error {
	err := r.Workloads.StopInstance(
		ctx, record.WorkloadID, record.InstanceID, workloads.DefaultTerminationGrace,
	)
	if err != nil {
		return fmt.Errorf("stop the launch's workload: %w", err)
	}

	return nil
}

// end records a launch's result, and what that means for its task, in one transaction. So
// no reader sees an ended launch beside an open task. A refused workload has its code in
// refusal.
func (r Runner) end(
	ctx context.Context, record agents.LaunchRecord, result agents.Result, refusal string,
) error {
	var ended bool

	err := r.Store.InTx(ctx, func(ctx context.Context) error {
		var err error

		ended, err = r.Store.EndLaunch(ctx, result)
		if err != nil || !ended {
			return err
		}

		return r.afterLaunch(ctx, result)
	})
	if err != nil {
		return fmt.Errorf("record the launch's result: %w", err)
	}

	// A repeated activity finds the launch ended, and records nothing.
	if ended {
		record.Result = result
		r.Records.End(ctx, record, refusal)
	}

	return nil
}

// afterLaunch decides what the end of a launch means for its task, in the transaction
// that ends the launch. This is the one place that decides whether a task gets a further
// launch after an interruption. So far, none does: the task ends as its launch did.
func (r Runner) afterLaunch(ctx context.Context, result agents.Result) error {
	_, err := r.Store.EndTask(ctx, agents.TaskEnd{
		LaunchID: result.LaunchID, Outcome: result.Outcome, Reason: result.Reason,
		ExitCode: result.ExitCode,
	})
	if err != nil {
		return fmt.Errorf("end the launch's task: %w", err)
	}

	return nil
}

// finish reads the output of a launch's instance, and records the launch's result.
func (r Runner) finish(
	ctx context.Context, record agents.LaunchRecord, instance workloads.Instance, beat func(),
) (bool, error) {
	reader := domain.NewOutputReader(record.Launch.Harness)

	missing, err := r.read(ctx, record, workloads.Stdout, reader.Stdout(), beat)
	if err != nil {
		return false, err
	}

	// Diagnostics that are missing don't change the outcome.
	_, err = r.read(ctx, record, workloads.Stderr, reader.Stderr(), beat)
	if err != nil {
		return false, err
	}

	err = r.end(ctx, record, domain.Conclude(record, instance, reader.Report(), missing), "")

	return err == nil, err
}

// read writes what the server has of one output stream to into, and says whether some
// of the stream is gone for good, also with a workload that was deleted meanwhile.
func (r Runner) read(
	ctx context.Context, record agents.LaunchRecord, stream workloads.Stream,
	into io.Writer, beat func(),
) (bool, error) {
	query := workloads.OutputQuery{
		ProjectID: r.ProjectID, WorkloadID: record.WorkloadID, InstanceID: record.InstanceID,
		Stream: stream, Offset: 0, Size: workloads.MaxOutputReadSize,
	}

	for {
		beat()

		slice, err := r.Workloads.ReadOutput(ctx, query)
		if errors.Is(err, workloads.ErrContentDamaged) ||
			errors.Is(err, workloads.ErrWorkloadNotFound) {
			return true, nil
		}

		if err != nil {
			return false, fmt.Errorf("read the launch's %s: %w", stream, err)
		}

		_, _ = into.Write(slice.Data) // A reader of output takes every write.

		if slice.End <= query.Offset {
			return slice.State == workloads.StreamMissing, nil
		}

		query.Offset = slice.End
	}
}
