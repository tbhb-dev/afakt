// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/guest/hostconn:hostconn_test --test_arg=-rapid.seed=SEED

const (
	exec, start, shutdown = "exec", "container.start", "shutdown"
	cancel, finish, both  = "cancel", "finish", "cancel and finish"
)

// job is a call in the guest, which works until it's finished.
type job struct {
	method             string
	finish             chan struct{}
	canceled, finished bool
}

// office is a guest with jobs, whose numbers are in their IDs.
type office struct {
	peer // Its answers also have what Canceled hears.

	jobs  []*job
	works sync.Map // the contexts of the jobs that work, by their IDs
}

func requestID(number int) string { return fmt.Sprintf("c_%026d", number) }

func work[P, R any](guest *office, result R) func(context.Context, P) (R, error) {
	return func(ctx context.Context, _ P) (R, error) {
		var number int

		callID := hostconn.RequestID(ctx)
		_, _ = fmt.Sscanf(callID, "c_%d", &number)

		guest.works.Store(callID, ctx)
		<-guest.jobs[number].finish
		guest.works.Delete(callID)

		if guest.stubborn(number) {
			return result, nil
		}

		return result, ctx.Err()
	}
}

// stubborn is an exec that works although it was canceled.
func (o *office) stubborn(number int) bool {
	return o.jobs[number].method == exec && number%2 == 1
}

func (o *office) canceled(callID guestv1.RequestId) {
	value, _ := o.works.Load(callID)
	ctx, works := value.(context.Context)

	o.answers <- fmt.Sprintf("heard %s, early: %v", callID, works && ctx.Err() == nil)
}

func (o *office) notify(method, params string) {
	o.calls <- fmt.Sprintf(`{"jsonrpc":"2.0","method":%q,"params":%s}`, method, params)
}

// open starts a job for each method.
func open(t *testing.T, methods []string) (*office, <-chan error, func()) {
	t.Helper()

	made := new(office)
	host, served, lose := serveCalls(t, hostconn.Calls{ //nolint:exhaustruct_v5 // enough of them
		Exec: work[guestv1.ExecParams](made, guestv1.ExecResult{ExecId: "", Started: true}),
		ContainerStart: work[guestv1.ContainerStartParams](
			made, guestv1.ContainerStartResult{Started: true},
		),
		Shutdown: work[guestv1.ShutdownParams](made, guestv1.ShutdownResult{Saved: nil}),
		Canceled: made.canceled,
	})
	made.peer = host
	params := map[string]string{exec: command, start: `{"name":"main"}`, shutdown: `{}`}

	for number, method := range methods {
		made.jobs = append(made.jobs, &job{method, make(chan struct{}), false, false})
		made.call(number, method, params[method])
		synctest.Wait()
	}

	return made, served, lose
}

// step cancels a job, finishes it, or does both at once. It returns what went wrong.
//
//nolint:cyclop // Each condition is a part of the model.
func (o *office) step(number int, action string) string {
	job, callID, want := o.jobs[number], requestID(number), 0
	weak := job.method == exec && !o.stubborn(number)
	must, may := weak && job.canceled, weak && (job.canceled || action == both) // be cut off

	if action != finish {
		job.canceled = true

		o.notify("$/cancelRequest", `{"id":"`+callID+`"}`)
	}

	if action != cancel && !job.finished {
		job.finished, want = true, 1

		close(job.finish)
	}

	synctest.Wait()

	answers := make([]string, len(o.answers))
	for index := range answers {
		answers[index] = <-o.answers
	}

	got := strings.Join(answers, ", ")
	heard := strings.Contains(got, "heard "+callID+", early: false")
	cut := strings.Count(got, `"code":-32800,"data":{"reason":"canceled"}`)
	worked := strings.Count(got, `"result":`)

	if cut+worked != want || cut > 0 && !may || worked > 0 && must ||
		job.method == exec && heard != (action != finish) {
		return fmt.Sprintf("%s %s: got %s\n", action, job.method, got)
	}

	return ""
}

// The host cancels calls, before or after their end, or at the same time. Each has
// one answer, and only an exec without a result is cut off. Its context ends before
// Canceled hears of it. A notification that's no cancel has no effect.
func TestCancelOthers(t *testing.T) {
	t.Parallel()

	type step struct {
		Number int
		Action string
	}

	rapid.Check(t, func(run *rapid.T) {
		methods := rapid.SliceOfN(rapid.SampledFrom([]string{exec, start}), 1, 8).Draw(run, "calls")
		methods = append(methods, shutdown)
		steps := rapid.SliceOf(rapid.Custom(func(run *rapid.T) step {
			return step{
				rapid.IntRange(0, len(methods)-1).Draw(run, "number"),
				rapid.SampledFrom([]string{cancel, finish, both}).Draw(run, "action"),
			}
		})).Draw(run, "steps")

		for number := range methods { // Each call ends.
			steps = append(steps, step{number, finish})
		}

		var wrong strings.Builder // Only a failure of run shrinks the case.

		synctest.Test(t, func(t *testing.T) {
			guest, _, _ := open(t, methods)
			guest.notify("$/cancelRequest", `{}`)
			guest.notify("$/cancelRequest", `{"id":7}`)
			guest.notify("later", `{"id":"`+requestID(0)+`"}`)

			for _, step := range steps {
				_, _ = wrong.WriteString(guest.step(step.Number, step.Action))
			}
		})

		if wrong.Len() > 0 {
			run.Fatal(wrong.String())
		}
	})
}

// Canceled calls that hang keep their places, but not the session.
func TestCancelHangs(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		guest, served, lose := open(t, slices.Repeat([]string{exec}, 16))
		for number, job := range guest.jobs {
			defer close(job.finish)

			_ = guest.step(number, cancel)
		}

		guest.call(20, exec, command)
		guest.expect(t, 20, `"reason":"too_many_calls"`)
		lose()
		synctest.Wait()

		if len(served) == 0 || <-served == nil {
			t.Error("the session goes on")
		}
	})
}
