// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package run

import (
	"context"
	"errors"
	"fmt"
	"io"
	"syscall"
	"time"

	module "go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

// EIO, below, is an error of this type.
var _ error = syscall.Errno(0)

// statusInterrupted is the exit status of a run that a second signal or a closed
// terminal ended.
const statusInterrupted = 2

// terminalGone is why a run ends whose person can't be reached anymore.
const terminalGone = "the terminal is gone"

// attendance is one run that waits for its command. The requests of work never
// hold up a signal, and neither does output that nobody reads.
type attendance struct {
	server  Server
	request Request
	created chan ids // Gets the IDs once the server has created the workload.
	done    chan ending

	id       *ids           // Nil until created has given it.
	signaled *module.Signal // The first signal.
}

// ids are the workload of a run and its first instance.
type ids struct{ workload, first string }

// ending is how the work of a run came out.
type ending struct {
	createErr error
	// lost is a failure that left the server's last word about the command unread.
	lost error
	// write is why the output couldn't be written.
	write    error
	instance *workloads.WorkloadInstance
	follow   error // Some output was lost.
}

// cutError ends a run while its output may still wait for a reader.
type cutError struct {
	why, hint string
}

func (e *cutError) Error() string { return e.why }

// Unwrap marks the end as one that the person asked for.
func (*cutError) Unwrap() error { return new(cli.CancelError) }

// Hint is the command that shows what became of the workload.
func (e *cutError) Hint() string { return e.hint }

// wait takes each signal until the work is done. A first Ctrl-C stops the command
// with INT, and a SIGTERM with TERM, with KILL 10 s later. A second signal ends
// the command at once. A terminal that's gone ends only the run, and the server
// stops the command once it hears nothing more.
func (a *attendance) wait(ctx context.Context) error {
	for {
		select {
		case made := <-a.created:
			a.id = &made
			if a.signaled != nil {
				a.stopSoon(ctx, *a.signaled)
			}
		case ended := <-a.done:
			return a.finish(ctx, ended)
		case signal := <-a.request.Signals.Interrupts:
			err := a.interrupt(ctx, signal)
			if err != nil {
				return err
			}
		case <-a.request.Signals.Gone:
			return &cutError{why: terminalGone, hint: ""}
		}
	}
}

func (a *attendance) interrupt(ctx context.Context, signal module.Signal) error {
	if signal == module.Terminate && a.request.Signals.TerminateMeansGone {
		return &cutError{why: "the console is closing", hint: ""}
	}

	if a.signaled == nil {
		a.signaled = &signal
		if a.id != nil {
			a.stopSoon(ctx, signal)
		}

		return nil
	}

	// The IDs can be there already, without the loop having taken them.
	select {
	case made := <-a.created:
		a.id = &made
	default:
	}

	if a.id == nil {
		return &cutError{why: unanswered, hint: listCommand}
	}

	err := stopWorkload(ctx, a.server, a.request.Ops, *a.id, stopBody(signal, "0s"),
		forceTimeout, a.request.Errors)

	name := cli.Escape(a.id.workload)
	if err != nil {
		return &cutError{
			why:  "workload " + name + " may still be running",
			hint: "afakt-next workload view " + name,
		}
	}

	return &cutError{why: "stopped waiting, so workload " + name + " stops its command", hint: ""}
}

// stopSoon asks for the stop of a first signal, without holding up a second one.
func (a *attendance) stopSoon(ctx context.Context, signal module.Signal) {
	id := *a.id

	// The warning of stopWorkload says all there is about a failure.
	go func() {
		_ = stopWorkload(ctx, a.server, a.request.Ops, id, stopBody(signal, terminationGrace),
			stopTimeout, a.request.Errors)
	}()
}

func stopBody(signal module.Signal, grace string) workloads.StopWorkloadInstanceJSONRequestBody {
	return workloads.StopWorkloadInstanceJSONRequestBody{
		Signal: new(workloads.WorkloadStopRequestSignal(signal)), TerminationGrace: &grace,
	}
}

// work creates the workload, copies its output, and reads how it ended.
func (a *attendance) work(ctx context.Context) {
	a.done <- a.follow(ctx)
}

func (a *attendance) follow(ctx context.Context) ending {
	var ended ending

	created, err := a.request.Ops.Create(ctx, a.server, a.request.Spec)
	if err != nil {
		ended.createErr = err

		return ended
	}

	made := ids{workload: created.Id, first: created.FirstInstanceID}
	a.created <- made

	// Also while the output waits for its reader.
	go a.alive(ctx, made)

	out := &checked{out: a.request.Out, err: nil}
	errOut := &checked{out: a.request.ErrOut, err: nil}

	ended.follow = a.request.Ops.Follow(
		ctx, a.server, made.workload, made.first, a.request.PollInterval, out, errOut,
	)
	ended.write = errors.Join(out.err, errOut.err)

	switch {
	case ended.write != nil:
		return ended
	case ended.follow != nil && !isOutputMissing(ended.follow):
		ended.lost = ended.follow

		return ended
	}

	limit := a.request.Patience
	if limit <= 0 {
		limit = serverfailure.Patience
	}

	ended.instance, ended.lost = waitEnded(
		ctx, patient{Server: a.server, limit: limit}, a.request.Ops, made.workload, made.first,
		a.request.PollInterval,
	)

	return ended
}

// alive tells the server again and again that the run still waits.
func (a *attendance) alive(ctx context.Context, made ids) {
	interval := a.request.AttendInterval
	if interval <= 0 {
		interval = attendInterval
	}

	here := true

	for {
		request, cancel := context.WithTimeout(ctx, attendTimeout)
		// A failure shows in the reads of the output and the state.
		_, _ = a.server.GetWorkloadInstanceWithResponse(request, made.workload, made.first,
			&workloads.GetWorkloadInstanceParams{Attend: &here})

		cancel()

		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// finish returns what the run returns once the work is done.
func (a *attendance) finish(ctx context.Context, ended ending) error {
	a.takeLate(ctx)

	switch {
	case ended.createErr != nil:
		return a.uncreated(ended.createErr)
	case ended.write != nil:
		return a.unwritten(ctx, ended.write)
	case ended.lost != nil:
		say(a.request.Errors, fmt.Sprintf("warning: lost the server, which stops workload %s "+
			"once it has heard nothing from run for 30 seconds\n", cli.Escape(a.id.workload)))

		return tool(ended.lost)
	// A signal before the command started leaves no status of one.
	case ended.instance.ExitCode == nil && a.signaled != nil:
		return tool(new(cli.CancelError))
	default:
		return instanceResult(ended.instance, ended.follow)
	}
}

// takeLate takes IDs that arrived as the work ended, before the loop could. A
// signal that came before them still asks for its stop.
func (a *attendance) takeLate(ctx context.Context) {
	select {
	case made := <-a.created:
		a.id = &made
		if a.signaled != nil {
			_ = stopWorkload(ctx, a.server, a.request.Ops, made,
				stopBody(*a.signaled, terminationGrace), stopTimeout, a.request.Errors)
		}
	default:
	}
}

// uncreated ends a run whose create gave no workload.
func (a *attendance) uncreated(why error) error {
	// Without an answer, there's no ID to stop the workload with.
	if a.signaled != nil && unknownResult(why) {
		return &unansweredCreateError{interrupt: new(cli.CancelError)}
	}

	return tool(why)
}

// unknownResult says whether the server may have done what a request asked.
func unknownResult(err error) bool {
	code, _ := cli.ErrorCode(err)

	return code == "unknown-result" || errors.Is(err, sdk.ErrUnknownResult)
}

// unwritten ends a run whose output has nowhere to go.
func (a *attendance) unwritten(ctx context.Context, why error) error {
	// A closed terminal fails a write with EIO. The server then ends the command.
	if errors.Is(why, syscall.EIO) {
		return &cutError{why: terminalGone, hint: ""}
	}

	_ = stopWorkload(ctx, a.server, a.request.Ops, *a.id,
		workloads.StopWorkloadInstanceJSONRequestBody{Signal: nil, TerminationGrace: nil},
		stopTimeout, a.request.Errors)

	return tool(why)
}

// checked keeps why a write of the output failed.
type checked struct {
	out io.Writer
	err error
}

func (c *checked) Write(data []byte) (int, error) {
	count, err := c.out.Write(data)
	if err != nil {
		c.err = fmt.Errorf("write the command's output: %w", err)
	}

	return count, errors.Join(err)
}
