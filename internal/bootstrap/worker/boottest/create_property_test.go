// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package boottest_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"

	"go.temporal.io/sdk/temporal"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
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
	exists     fate = "exists"       // The launch starts a machine, and is refused for good.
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
	broken   error //exhaustruct:optional // What withdraw's calls fail with, instead of errFault.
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

		if a.fate == exists {
			return os.ErrExist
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

// withdraws is a call of withdraw. Only the fate that names this call makes it fail.
func (a *attempt) withdraws(ctx context.Context, wrong fate, effect func() error) error {
	a.pause(struct{}{})

	if a.fate == wrong || ctx.Err() != nil {
		return errors.Join(cmp.Or(a.broken, errFault), ctx.Err())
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

// moves draws the steps of a case. More fates than the usual ones can be drawn.
func moves(more ...fate) *rapid.Generator[[]move] {
	fates := append([]fate{works, works, fails, unanswered}, more...)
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

// finish lets every attempt end while nothing goes wrong, and returns the workload's state.
func (j *job) finish(ctx context.Context) (workload.State, error) {
	for left := j.running(); len(left) > 0; left = j.running() {
		j.step(ctx, left[0], works)
	}

	record, err := j.store.ReadWorkload(ctx, j.request.Workload.ID)

	return record.Workload.State, errors.Join(err)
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

		state, err := work.finish(ctx)
		if err != nil {
			run.Fatal(err)
		}

		if (state != workload.Idle && state != workload.Lost) ||
			work.machine.running != (state == workload.Idle) {
			run.Fatalf("a workload is %s, and its machine runs: %t", state, work.machine.running)
		}
	})
}

// paused returns a create that is about to launch.
func (j *job) paused(ctx context.Context) *attempt {
	create := j.begin(ctx, true)
	for !create.launched {
		create.step(works)
	}

	return create
}

// destroy runs a cleanup to its end.
func (j *job) destroy(ctx context.Context) {
	for cleanup := j.begin(ctx, false); !cleanup.ended; {
		cleanup.step(works)
	}
}

// report is what a test reads of one fault report in the log.
type report struct{ level, fault, subject, state, source, lastError string }

// lateReport is the report of a create that leaves the machine of a workload.
func lateReport(id, lastError string) report {
	return report{
		"ERROR", faults.CreateFinishesLate.String(), id, string(faults.Unresolved),
		"workload.withdraw", lastError,
	}
}

// capture writes the program's log as JSON into the returned buffer until the test ends.
func capture(t *testing.T) *bytes.Buffer {
	t.Helper()

	var logs bytes.Buffer

	previous := slog.Default()

	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return &logs
}

// reports lists the fault reports in a log.
func reports(logs *bytes.Buffer) ([]report, error) {
	var found []report

	for line := range strings.Lines(logs.String()) {
		var fields map[string]any

		err := json.Unmarshal([]byte(line), &fields)
		if err != nil {
			return nil, errors.Join(err)
		}

		text := func(key string) string { return fmt.Sprint(fields[key]) }
		if text("msg") == "fault" {
			found = append(found, report{
				text("level"), text("fault"), text("subject"),
				text("state"), text("source"), text("last_error"),
			})
		}
	}

	return found, nil
}

// lateCase is one order in which creates launch late, or fail.
type lateCase struct {
	twice   bool   //exhaustruct:optional // A second create waits at its launch beside the first.
	current bool   //exhaustruct:optional // No cleanup runs first, so the workload isn't ending.
	calls   []fate // How the launch goes, and each call after it. The last one repeats.
	cancel  bool   //exhaustruct:optional // The attempt's context ends after the launch.
	broken  error  //exhaustruct:optional // What withdraw's failing call returns.

	want    error
	final   bool //exhaustruct:optional // Temporal doesn't try again.
	state   workload.State
	left    bool     //exhaustruct:optional // The machine stays.
	reports []string //exhaustruct:optional // The last error of each report.
}

// run returns the creates of a case after their end.
func (c lateCase) run(ctx context.Context, work *job) []*attempt {
	creates := []*attempt{work.paused(ctx)}
	if c.twice {
		creates = append(creates, work.paused(ctx))
	}

	if !c.current {
		work.destroy(ctx)
	}

	for _, late := range creates {
		late.broken = c.broken

		for call := 0; !late.ended; call++ {
			late.step(c.calls[min(call, len(c.calls)-1)])

			if c.cancel && call == 0 {
				late.cancel()
			}
		}
	}

	return creates
}

// lateCases are the shortest orders in which a create launches after the cleanup, or
// fails while the workload isn't ending.
func lateCases() map[string]lateCase {
	const (
		lost         = workload.Lost
		provisioning = workload.WorkloadProvisioning
		unreadable   = "read the workload: injected fault"
		stays        = "end the virtual machine: injected fault"
	)

	stale := workload.ErrStaleGeneration
	hangs := faults.Wrap(faults.SupervisorHangs, "", errFault)

	return map[string]lateCase{
		"refused write": {calls: []fate{works}, want: stale, state: lost},
		"failed launch": {calls: []fate{unanswered, works}, want: errFault, state: lost},
		"failed health": {calls: []fate{works, fails}, want: errFault, state: lost},
		"canceled":      {calls: []fate{works}, cancel: true, want: context.Canceled, state: lost},
		"unread record": {
			calls: []fate{works, unread}, want: stale, state: lost,
			left: true, reports: []string{unreadable},
		},
		"kill fails": {
			calls: []fate{works, unkillable}, want: stale, state: lost,
			left: true, reports: []string{stays},
		},
		"discard fails": {
			calls: []fate{unanswered, unkillable}, want: errFault, state: lost,
			left: true, reports: []string{stays},
		},
		"another fault": {
			calls: []fate{works, unkillable}, broken: hangs, want: stale, state: lost, left: true,
			reports: []string{"end the virtual machine: supervisor-hangs: injected fault"},
		},
		"refused for good": {
			calls: []fate{exists, works}, want: os.ErrExist, final: true, state: lost,
		},
		"refused for good, machine stays": {
			calls: []fate{exists, unkillable}, want: os.ErrExist, final: true, state: lost,
			left: true, reports: []string{stays},
		},
		"not ending": {
			current: true, calls: []fate{unanswered, works}, want: errFault,
			state: provisioning, left: true,
		},
		"idle without an answer, unread": {
			current: true, calls: []fate{works, works, unanswered, unread}, want: errFault,
			state: workload.Idle, left: true, reports: []string{unreadable},
		},
		"no launch, unread": {
			current: true, calls: []fate{fails, unread}, want: errFault,
			state: provisioning, reports: []string{unreadable},
		},
		"two late creates": {
			twice: true, calls: []fate{works, unkillable}, want: stale, state: lost,
			left: true, reports: []string{stays, stays},
		},
	}
}

// A late or failed create keeps its own error. If it can't end a machine that it has
// to end, or can't read whether it has to, one report names the workload and the
// reason.
//
//nolint:paralleltest // It replaces the program's log.
func TestLateCreate(t *testing.T) {
	logs := capture(t)
	ctx := t.Context()

	store, err := sqlite.Open(ctx, ":memory:")
	check(t, err)

	defer func() { _ = store.Close() }()

	for name, test := range lateCases() {
		logs.Reset()
		test.check(ctx, t, name, &job{store: store, request: resource(), creates: 2}, logs)
	}
}

// check runs a case, and compares what it left with what it should have.
func (c lateCase) check(
	ctx context.Context, t *testing.T, name string, work *job, logs *bytes.Buffer,
) {
	t.Helper()

	for _, late := range c.run(ctx, work) {
		//nolint:errorlint // Temporal looks at the type of the error itself.
		failure, direct := late.err.(*temporal.ApplicationError)
		if !errors.Is(late.err, c.want) || (direct && failure.NonRetryable()) != c.final {
			t.Error(name, late.err)
		}
	}

	want := make([]report, 0, len(c.reports))
	for _, reason := range c.reports {
		want = append(want, lateReport(work.request.Workload.ID, reason))
	}

	record, readErr := work.store.ReadWorkload(ctx, work.request.Workload.ID)
	found, logErr := reports(logs)

	if errors.Join(readErr, logErr) != nil || record.Workload.State != c.state ||
		work.machine.running != c.left || !slices.Equal(found, want) {
		t.Error(name, readErr, logErr, record.Workload.State, work.machine, found)
	}
}

// unreported says whether a workload is lost, its machine runs, and no report says so.
// Every attempt has to have ended.
func unreported(work *job, state workload.State, logs *bytes.Buffer) (bool, error) {
	found, err := reports(logs)
	want := lateReport(work.request.Workload.ID, "")
	told := slices.ContainsFunc(found, func(got report) bool {
		got.lastError = ""

		return got == want
	})

	return state == workload.Lost && work.machine.running && !told, err
}

// leftBehind runs a late create that can't end its machine, and checks for its report.
func leftBehind(ctx context.Context, t *testing.T, work *job, logs *bytes.Buffer) {
	t.Helper()

	late := work.paused(ctx)
	work.destroy(ctx)
	late.step(works)

	for !late.ended {
		late.step(unkillable)
	}

	state, err := work.finish(ctx)
	check(t, err)

	missing, err := unreported(work, state, logs)
	check(t, err)

	if state != workload.Lost || !work.machine.running || missing {
		t.Fatalf(
			"a workload is %s, its machine runs: %t, the log: %s",
			state,
			work.machine.running,
			logs,
		)
	}
}

// A lost workload whose machine still runs has a report in the log. This holds in
// any order of the attempts' calls, if the worker doesn't crash, even if withdraw
// can't read the record or end the machine.
//
//nolint:paralleltest // It replaces the program's log.
func TestLeftMachineHasReport(t *testing.T) {
	logs := capture(t)
	ctx := t.Context()

	store, err := sqlite.Open(ctx, ":memory:")
	check(t, err)

	defer func() { _ = store.Close() }()

	// One order that leaves a machine, whatever rapid draws.
	leftBehind(ctx, t, &job{store: store, request: resource(), creates: 1}, logs)

	rapid.Check(t, func(run *rapid.T) {
		logs.Reset()

		creates := rapid.IntRange(1, 3).Draw(run, "creates")
		work := &job{store: store, request: resource(), creates: creates}
		// Half the cases start where Temporal gives up on a create that hasn't launched.
		if rapid.Bool().Draw(run, "gaveUp") {
			work.paused(ctx)
			work.next(ctx)
		} else {
			work.begin(ctx, true)
		}

		for _, drawn := range moves(unread, unkillable).Draw(run, "moves") {
			work.play(ctx, drawn)
		}

		// The attempts that are left end with the newest one, so that a cleanup often
		// comes before an older create launches. The drawn fate keeps failing in them.
		last := rapid.SampledFrom([]fate{works, unread, unkillable}).Draw(run, "last")
		for left := work.running(); len(left) > 0; left = work.running() {
			work.step(ctx, left[len(left)-1], last)
		}

		state, err := work.finish(ctx)
		if err != nil {
			run.Fatal(err)
		}

		missing, err := unreported(work, state, logs)
		if err != nil || missing {
			run.Fatalf("a machine runs without a report: %v, the log: %s", err, logs)
		}
	})
}
