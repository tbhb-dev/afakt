// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package boottest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"strings"
	"testing"

	"go.temporal.io/sdk/temporal"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/bootstrap/worker/boottest:boottest_test --test_arg=-rapid.seed=SEED

// The errortype analyzer needs this to know how the type is used.
var _ error = (*temporal.ApplicationError)(nil)

var (
	errFault   = errors.New("injected fault")
	errRefused = errors.New("the supervisor refused the owner")
)

// fate is how a call goes.
type fate string

const (
	works      fate = "works"
	fails      fate = "fails"        // It changes nothing.
	unanswered fate = "no answer"    // It takes effect, but its caller gets an error.
	unread     fate = "unread"       // withdraw can't read the record.
	unkillable fate = "can't end it" // withdraw can't end the machine.
)

// machine stands in for a workload's supervisor and its VM. It has the
// supervisor's rule about owners, which vmprovidertest leaves out.
type machine struct {
	running, adopted bool
	owner            workload.Owner
}

func (m *machine) adopt(owner workload.Owner) error {
	if owner.Generation < m.owner.Generation || (m.adopted && owner == m.owner) {
		return errRefused
	}

	m.owner, m.adopted = owner, true

	return nil
}

func (m *machine) kill(owner workload.Owner) error {
	if m.running && owner != m.owner {
		return errRefused
	}

	m.running = false

	return nil
}

// attempt is one run of an activity, with its own view of the store and the
// provider. It pauses before each call, so the test picks the order of them all.
type attempt struct {
	port.WorkloadStore

	machine *machine
	cancel  context.CancelFunc
	creates bool

	resume func() (struct{}, bool) //exhaustruct:optional
	pause  func(struct{}) bool     //exhaustruct:optional
	fate   fate                    //exhaustruct:optional
	// From the launch on, only withdraw reads the record or ends the machine.
	launched bool  //exhaustruct:optional
	ended    bool  //exhaustruct:optional
	err      error //exhaustruct:optional
}

func (a *attempt) ReadWorkload(ctx context.Context, key string) (workload.Resource, error) {
	var record workload.Resource

	read := func() error {
		var err error

		record, err = a.WorkloadStore.ReadWorkload(ctx, key)

		return errors.Join(err)
	}

	if a.launched {
		err := a.withdraws(ctx, unread, read)

		return record, err
	}

	err := a.call(ctx, read)

	return record, err
}

func (a *attempt) InsertWorkload(ctx context.Context, record workload.Resource) error {
	return a.call(ctx, func() error {
		return errors.Join(a.WorkloadStore.InsertWorkload(ctx, record))
	})
}

func (a *attempt) UpdateWorkloadState(
	ctx context.Context, owner workload.Owner, from, next workload.State, generation uint64,
) error {
	return a.call(ctx, func() error {
		return errors.Join(
			a.WorkloadStore.UpdateWorkloadState(ctx, owner, from, next, generation),
		)
	})
}

// Launch starts a machine or adopts the running one. Without an answer, the
// machine runs, but this attempt never adopted it.
//
//nolint:ireturn // Implements the provider port.
func (a *attempt) Launch(ctx context.Context, spec workload.WorkloadSpec) (port.Guest, error) {
	a.launched = true

	err := a.call(ctx, func() error {
		if !a.machine.running {
			*a.machine = machine{running: true, adopted: false, owner: spec.Owner}
		}

		if a.fate == unanswered {
			return errFault
		}

		return a.machine.adopt(spec.Owner)
	})
	if err != nil {
		return nil, err
	}

	return handle{Guest: nil, by: a, owner: spec.Owner}, nil
}

func (a *attempt) Discard(ctx context.Context, spec workload.WorkloadSpec) error {
	discard := func() error {
		if !a.machine.running {
			return nil
		}

		err := a.machine.adopt(spec.Owner)
		if err != nil {
			return err
		}

		return a.machine.kill(spec.Owner)
	}

	if a.launched {
		return a.withdraws(ctx, unkillable, discard)
	}

	return a.call(ctx, discard)
}

// step lets the attempt make its next call, and run on until the one after it.
func (a *attempt) step(next fate) {
	a.fate = next

	_, more := a.resume()
	a.ended = !more
}

func (a *attempt) call(ctx context.Context, effect func() error) error {
	a.pause(struct{}{})

	if a.fate == fails || ctx.Err() != nil {
		return errors.Join(errFault, ctx.Err())
	}

	err := effect()

	if a.fate == unanswered {
		return errFault
	}

	return err
}

// withdraws is a call of withdraw. A drawn fault doesn't reach it, because the
// property assumes that withdraw can read the record and end the machine.
func (a *attempt) withdraws(ctx context.Context, wrong fate, effect func() error) error {
	a.pause(struct{}{})

	if a.fate == wrong || ctx.Err() != nil {
		return errors.Join(errFault, ctx.Err())
	}

	return effect()
}

// handle is what one attempt holds of the machine.
type handle struct {
	port.Guest

	by    *attempt
	owner workload.Owner
}

func (h handle) Health(ctx context.Context) error {
	return h.by.call(ctx, func() error { return nil })
}

func (h handle) Kill(ctx context.Context) error {
	return h.by.withdraws(ctx, unkillable, func() error { return h.by.machine.kill(h.owner) })
}

// job stands in for the create workflow and Temporal. It waits for its newest
// attempt, and starts the next one when that fails or when it stops waiting.
type job struct {
	store    port.WorkloadStore
	request  workload.Resource
	creates  int        // How many creates may still start.
	machine  machine    //exhaustruct:optional
	attempts []*attempt //exhaustruct:optional
	done     bool       //exhaustruct:optional
}

func (j *job) begin(ctx context.Context, creates bool) *attempt {
	ctx, cancel := context.WithCancel(ctx)
	run := &attempt{WorkloadStore: j.store, machine: &j.machine, cancel: cancel, creates: creates}
	worker := activities.ResourceWorkloads{Store: run, Provider: run}

	activity := worker.DestroyWorkload
	if creates {
		activity = worker.CreateWorkload
		j.creates--
	}

	// A coroutine runs only while the test waits for it, so no two attempts overlap.
	run.resume, _ = iter.Pull(func(pause func(struct{}) bool) {
		defer cancel()

		run.pause = pause
		run.err = activity(ctx, j.request)
	})
	j.attempts = append(j.attempts, run)

	return run
}

// next starts the attempt that follows the newest one.
func (j *job) next(ctx context.Context) {
	newest := j.attempts[len(j.attempts)-1]

	failure, ok := errors.AsType[*temporal.ApplicationError](newest.err)
	j.begin(ctx, newest.creates && j.creates > 0 && (!ok || !failure.NonRetryable()))
}

// step lets an attempt go on, and the workflow react to its end.
func (j *job) step(ctx context.Context, run *attempt, next fate) {
	run.step(next)

	if !run.ended || run != j.attempts[len(j.attempts)-1] {
		return
	}

	j.done = run.err == nil
	if !j.done {
		j.next(ctx)
	}
}

// running lists the attempts that haven't ended, the oldest one first.
func (j *job) running() []*attempt {
	var left []*attempt

	for _, run := range j.attempts {
		if !run.ended {
			left = append(left, run)
		}
	}

	return left
}

// move is one drawn step of a case.
type move struct {
	attempt int // Counts the running attempts from the oldest one, and starts again.
	calls   int // How many calls it makes. All but the last one work.
	fate    fate
	cancel  bool // The attempt's context ends before the last call.
	giveUp  bool // Afterward, the workflow stops waiting for its newest attempt.
}

// GoString is how rapid prints a step of a failed case.
func (m move) GoString() string {
	return fmt.Sprintf("{attempt %d, %d calls, the last one %s, cancel=%t giveUp=%t}",
		m.attempt, m.calls, m.fate, m.cancel, m.giveUp)
}

func moves() *rapid.Generator[[]move] {
	fates := []fate{works, works, fails, unanswered}
	rarely := rapid.Map(rapid.IntRange(0, 2), func(n int) bool { return n == 2 })

	return rapid.SliceOfN(rapid.Custom(func(run *rapid.T) move {
		return move{
			attempt: rapid.IntRange(0, 3).Draw(run, "attempt"),
			calls:   rapid.SampledFrom([]int{1, 2, 4, 8}).Draw(run, "calls"),
			fate:    rapid.SampledFrom(fates).Draw(run, "fate"),
			cancel:  rarely.Draw(run, "cancel"),
			giveUp:  rarely.Draw(run, "giveUp"),
		}
	}), 5, 60)
}

// play makes one drawn move, unless every attempt has ended.
func (j *job) play(ctx context.Context, drawn move) {
	running := j.running()
	if len(running) == 0 {
		return
	}

	chosen := running[drawn.attempt%len(running)]
	for call := 1; call < drawn.calls && !chosen.ended; call++ {
		j.step(ctx, chosen, works)
	}

	if drawn.cancel {
		chosen.cancel()
	}

	if !chosen.ended {
		j.step(ctx, chosen, drawn.fate)
	}

	if drawn.giveUp && !j.done {
		j.next(ctx)
	}
}

// Once every attempt has ended, a lost workload has no virtual machine, and an
// idle one still has its own: no late attempt ended the machine of a newer owner.
// This holds in any order of the attempts' calls, if the worker doesn't crash, and
// withdraw can read the record and end the machine.
func TestLostHasNoMachine(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	store, err := sqlite.Open(ctx, ":memory:")
	check(t, err)

	defer func() { _ = store.Close() }()

	rapid.Check(t, func(run *rapid.T) {
		creates := rapid.IntRange(1, 3).Draw(run, "creates")
		work := &job{store: store, request: resource(), creates: creates}
		work.begin(ctx, true)

		for _, drawn := range moves().Draw(run, "moves") {
			work.play(ctx, drawn)
		}

		// From here on nothing goes wrong, so each attempt soon ends.
		for left := work.running(); len(left) > 0; left = work.running() {
			work.step(ctx, left[0], works)
		}

		record, err := store.ReadWorkload(ctx, work.request.Workload.ID)
		if err != nil {
			run.Fatal(err)
		}

		state := record.Workload.State
		if (state != workload.Idle && state != workload.Lost) ||
			work.machine.running != (state == workload.Idle) {
			run.Fatalf("a workload is %s, and its machine runs: %t", state, work.machine.running)
		}
	})
}

// overtaken returns a create that is about to launch, after the cleanup recorded lost.
func overtaken(ctx context.Context, work *job) *attempt {
	late := work.begin(ctx, true)
	for !late.launched {
		late.step(works)
	}

	for cleanup := work.begin(ctx, false); !cleanup.ended; {
		cleanup.step(works)
	}

	return late
}

// These are the shortest orders in which a create launches after the cleanup. It
// ends its own machine and keeps its own error. If it can't end the machine, the
// log names the workload and the reason.
//
//nolint:paralleltest // It replaces the program's log.
func TestLateCreate(t *testing.T) {
	var logs bytes.Buffer

	previous := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	ctx := t.Context()

	store, err := sqlite.Open(ctx, ":memory:")
	check(t, err)

	defer func() { _ = store.Close() }()

	for name, test := range map[string]struct {
		launch, rest fate // How the launch goes, and each call after it.
		cancel       bool // The attempt's context ends after the launch.
		want         error
		left         bool // The machine stays, and the log says so.
	}{
		"refused write":    {works, works, false, workload.ErrStaleGeneration, false},
		"failed launch":    {unanswered, works, false, errFault, false},
		"failed health":    {works, fails, false, errFault, false},
		"canceled":         {works, works, true, context.Canceled, false},
		"unread record":    {works, unread, false, workload.ErrStaleGeneration, true},
		"machine won't go": {works, unkillable, false, workload.ErrStaleGeneration, true},
	} {
		logs.Reset()

		work := &job{store: store, request: resource(), creates: 1}
		late := overtaken(ctx, work)
		late.step(test.launch)

		if test.cancel {
			late.cancel()
		}

		for !late.ended {
			late.step(test.rest)
		}

		if !errors.Is(late.err, test.want) || work.machine.running != test.left {
			t.Error(name, late.err, work.machine)
		}

		logged := logs.String()
		if test.left != (strings.Contains(logged, work.request.Workload.ID) &&
			strings.Contains(logged, errFault.Error())) {
			t.Error(name, "log: ", logged)
		}
	}
}
