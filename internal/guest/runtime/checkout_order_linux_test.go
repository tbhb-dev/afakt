// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/containerd/containerd/v2/pkg/oci"
	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
)

// The states of a boot's checkout in the model.
type state int

const (
	none state = iota
	runs
	succeeded
	broke
)

// order is one boot of a workload, and a model of what it must answer.
type order struct {
	subject *Workload
	daemon  *stepper

	created, started, stopped bool

	checkout state
	params   guestv1.WorkspaceCheckoutParams // of the one that ran
	answer   string                          // its reason, or ""
	answers  []chan string                   // of the calls that wait for it
	cancel   context.CancelFunc              // of the first of them

	running chan struct{} // gets a value once its script runs
	release chan struct{} // ends its input
}

func newOrder(t *testing.T) *order {
	t.Helper()

	subject, daemon, _ := workload(t)
	//nolint:exhaustruct_v5 // Nothing has happened yet.
	steps := &stepper{
		first: daemon, workspace: t.TempDir(), specs: map[string]*oci.Spec{},
		before: map[string]string{copyContainer: reads, verifyContainer: "exit 0;"},
	}
	subject.Daemon, subject.Workspace, subject.Logs = steps, steps.workspace, t.TempDir()

	//nolint:exhaustruct_v5 // Nothing has happened yet.
	o := &order{
		subject: subject, daemon: steps, running: make(chan struct{}, 1), release: make(chan struct{}),
	}
	subject.Serve = o.serve

	return o
}

func (o *order) serve(_ string, _ guestv1.ExecTunnel, task *hostconn.Task) error {
	select {
	case o.running <- struct{}{}:
	default: // a second checkout, which the step's check finds
	}

	go o.feed(task.Process)

	var err error
	for buffer := make([]byte, 64); err == nil; {
		_, _, err = task.Output.Read(context.Background(), buffer)
	}

	task.Output.Close()

	return nil
}

// feed sends the bundle of one byte, and ends it on release.
func (o *order) feed(process hostconn.Process) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	over := make(chan struct{})

	go func() {
		defer close(over)

		_, _ = process.ExitCode(ctx)
	}()

	_, err := process.Write([]byte("x"))
	if err == nil {
		select {
		case <-o.release:
			_ = process.CloseWrite()
		case <-over:
		}
	}
}

// call makes a checkout in the background.
func (o *order) call(
	ctx context.Context, params guestv1.WorkspaceCheckoutParams,
) chan string {
	answer := make(chan string, 1)

	go func() {
		_, err := o.subject.WorkspaceCheckout(ctx, params)
		reason, _ := failureOf(err)

		answer <- reason
	}()

	return answer
}

// refusal is why a checkout can't run now, or "" if it can.
func (o *order) refusal(params guestv1.WorkspaceCheckoutParams) string {
	switch {
	case o.stopped:
		return refusedShutdown
	case o.checkout != none && params.Id != o.params.Id:
		return exists
	case o.checkout != none:
		return ""
	case !o.created:
		return noContainer
	case o.started:
		return startedOnce
	default:
		return ""
	}
}

func (o *order) start(run *rapid.T, id string) {
	//nolint:exhaustruct_v5 // What the rules want.
	params := guestv1.WorkspaceCheckoutParams{
		Id: id, Format: guestv1.ObjectFormatSha1, Commit: strings.Repeat("a", 40), Size: 1,
		Tunnel: guestv1.ExecTunnel{Id: "out", InputId: "in", Offset: nil},
	}
	want := o.refusal(params)

	switch {
	case want != "":
		o.expect(run, "checkout", <-o.call(context.Background(), params), want)
	case o.checkout == runs:
		o.answers = append(o.answers, o.call(context.Background(), params)) // a repeat
	case o.checkout != none:
		o.expect(run, "repeat", <-o.call(context.Background(), params), o.answer)
	default:
		ctx, cancel := context.WithCancel(context.Background())
		o.checkout, o.params, o.cancel = runs, params, cancel
		o.answers = []chan string{o.call(ctx, params)}

		<-o.running
	}
}

// finish takes the answers of the checkout that runs, which have to be reason.
func (o *order) finish(run *rapid.T, reason string) {
	o.checkout, o.answer = broke, reason
	if reason == "" {
		o.checkout = succeeded
	}

	for _, answer := range o.answers {
		o.expect(run, "answer", <-answer, reason)
	}

	o.answers = nil
}

func (o *order) expect(run *rapid.T, what, got, want string) {
	if got != want {
		run.Fatalf("%s: got %q, want %q, state %+v", what, got, want, *o)
	}
}

// main makes a container.start, and checks that process 1 starts only when it may.
func (o *order) main(run *rapid.T) {
	_, err := o.subject.ContainerStart(context.Background(),
		guestv1.ContainerStartParams{Name: "main"}) //nolint:exhaustruct_v5 // No streams.

	got := ""
	if err != nil {
		got = err.Error()
	}

	want := ""

	switch {
	case o.stopped:
		want = refusedShutdown
	case !o.created:
		want = noContainer
	case o.started:
	case o.checkout == runs:
		want = "checkout_running"
	case o.checkout == broke:
		want = startBlocked
	default:
		o.started = true
	}

	o.expect(run, "start", got, want)
}

func (o *order) create(t *testing.T, run *rapid.T) {
	t.Helper()

	_, got := call(t, o.subject.ContainerCreate, command)

	want := worked
	if o.stopped {
		want = refusedShutdown
	}

	o.created = o.created || !o.stopped
	o.expect(run, "create", got, want)
}

func (o *order) finishScript(run *rapid.T) {
	if o.checkout != runs {
		run.Skip("no checkout runs")
	}

	reason := ""
	if rapid.Bool().Draw(run, "fail") {
		reason = failedReason

		err := os.WriteFile(o.daemon.workspace+"/fail", nil, 0o600)
		if err != nil {
			run.Fatal(err)
		}
	}

	close(o.release)
	o.finish(run, reason)
}

func (o *order) cancelFirst(run *rapid.T) {
	if o.checkout != runs {
		run.Skip("no checkout runs")
	}

	o.cancel()
	o.finish(run, wasCanceled)
}

func (o *order) shutdown(run *rapid.T) {
	err := o.subject.Stop(context.Background())
	o.stopped = true

	if o.checkout == runs {
		if o.subject.checkout.running() {
			run.Fatal("Stop returned while the checkout ran")
		}

		o.finish(run, refusedShutdown)
	}

	if err != nil {
		run.Fatal(err)
	}
}

// check holds after each step: the main process never runs beside a checkout or
// after a failed one, and a boot has at most one checkout.
func (o *order) check(run *rapid.T) {
	open, made := o.daemon.containers()
	copies := len(slices.DeleteFunc(made, func(name string) bool { return name != copyContainer }))

	o.subject.mu.Lock()
	main := o.subject.main != nil
	o.subject.mu.Unlock()

	beside := o.checkout == runs || o.checkout == broke || len(open) != 0
	if main && beside || copies > 1 {
		run.Fatalf("main %t, containers %v, %d checkouts, %+v", main, open, copies, *o)
	}
}

func (o *order) actions(t *testing.T) map[string]func(*rapid.T) {
	t.Helper()

	return map[string]func(*rapid.T){
		"create": func(run *rapid.T) { o.create(t, run) },
		"checkout": func(run *rapid.T) {
			o.start(run, rapid.SampledFrom([]string{"a", "b"}).Draw(run, "id"))
		},
		"start":    o.main,
		"release":  o.finishScript,
		"cancel":   o.cancelFirst,
		byShutdown: o.shutdown,
		"":         o.check,
	}
}

// close ends what the run left.
func (o *order) close(run *rapid.T) {
	err := o.subject.Stop(context.Background())
	for _, answer := range o.answers {
		<-answer
	}

	if o.cancel != nil {
		o.cancel()
	}

	if o.started {
		o.daemon.exit(0)
	}

	if err != nil && !errors.Is(err, context.Canceled) {
		run.Fatal(err)
	}
}

// Over any order of create, checkout, start, repeat, cancel and shutdown, the
// main process never starts beside a checkout or after a failed one, and at most
// one checkout runs for each boot.
func TestCheckoutAnyOrder(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		boot := newOrder(t)
		defer boot.close(run)

		run.Repeat(boot.actions(t))
	})
}
