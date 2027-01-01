// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// limited returns the records of a claimed instance with these limits.
func limited(t *testing.T, deadline, expires time.Time) *recorder {
	t.Helper()

	provider := managedProvider(t)
	rec := recorderOf(managedFolder(t, provider, profileOwner))

	var record claimed

	record.ManagedInstance = rec.boot.ManagedInstance
	record.Deadline, record.ExpiresAt = deadline, expires

	err := errors.Join(
		os.Remove(filepath.Join(rec.dir, claimRecord)),
		writeRecord(provider.records, rec.dir, claimRecord, record),
	)
	if err != nil {
		t.Fatal(err)
	}

	return rec
}

// after is the limit that's this long from now. Zero is no limit.
func after(limit time.Duration) time.Time {
	if limit == 0 {
		return time.Time{}
	}

	return time.Now().Add(limit).UTC().Round(0)
}

// limitCase is a workload with limits, from its start, and what ends it.
type limitCase struct {
	deadline, expires time.Duration // Zero is no limit.
	limit             time.Duration // The one that ends it.
	reason            string        // Empty if nothing ends it.
}

// Safety: a supervisor never ends its workload before the limit, be it a
// deadline, a time to live or none. Liveness: it stores why and ends the workload
// within a second of the limit, with the default grace period.
func TestSupervisorEndsAtItsLimit(t *testing.T) {
	t.Parallel()

	const (
		soon  = time.Minute + time.Second/2
		later = time.Hour + time.Second/4
	)

	for name, test := range map[string]limitCase{
		"a deadline":     {soon, 0, soon, workloads.DeadlineReason},
		"a time to live": {0, soon, soon, workloads.ExpiredReason},
		"the earlier":    {later, soon, soon, workloads.ExpiredReason},
		"no limit":       {0, 0, 0, ""},
		"not over yet":   {4 * time.Hour, 0, 0, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, test.run)
		})
	}
}

func (test limitCase) run(t *testing.T) {
	began := time.Now()
	rec := limited(t, after(test.deadline), after(test.expires))
	done, failed := make(chan struct{}), make(chan error, 1)

	var ends []time.Duration

	go func() {
		failed <- endAtLimit(done, rec, func(grace time.Duration) {
			if grace == workloads.DefaultTerminationGrace {
				ends = append(ends, time.Since(began))
			}
		})
	}()

	time.Sleep(3 * time.Hour)
	synctest.Wait()
	close(done)

	var record caused

	_, err := readRecord(rec.dir, causeRecord, &record)

	err = errors.Join(err, <-failed)
	if err != nil || record.Reason != test.reason {
		t.Fatalf("stored %q, %v; want %q", record.Reason, err, test.reason)
	}

	if test.reason == "" && len(ends) != 0 ||
		test.reason != "" && (len(ends) != 1 || ends[0] < test.limit ||
			ends[0] > test.limit+time.Second) {
		t.Errorf("ended after %v; want once, within a second of %v", ends, test.limit)
	}
}

type delivery struct {
	name guestv1.SignalName
	at   time.Duration
}

// stubborn is a main process that only KILL ends.
type stubborn struct {
	standIn

	began   time.Time
	refuses int // The first signals that don't get there.
	exit    func()

	mu    sync.Mutex
	tries int
	got   []delivery
}

func newStubborn(refuses int) *stubborn {
	process := new(stubborn)
	process.standIn, process.began, process.refuses = guestThat(saves), time.Now(), refuses
	process.exit = func() {}

	return process
}

func (s *stubborn) Signal(
	_ context.Context, params guestv1.SignalParams,
) (guestv1.SignalResult, error) {
	var result guestv1.SignalResult

	s.mu.Lock()
	defer s.mu.Unlock()

	s.tries++
	if s.tries <= s.refuses {
		return result, errGone
	}

	s.got = append(s.got, delivery{params.Signal, time.Since(s.began)})
	if params.Signal == signalKill {
		s.exit()
	}

	return result, nil
}

// secondEnd is another end of a workload than its limit.
type secondEnd struct {
	at   time.Duration // Zero is no second end.
	gone bool          // The worker's program ends, in place of a stop.
}

const stoppedLimit = time.Minute + time.Second/2

// Safety: a second end sends no second TERM and cuts no grace period: a worker's
// stop for the same limit, before or after it, or the end of the worker's
// program. Liveness: a process that ignores TERM is killed within a second of the
// limit plus its grace period, and then the machine goes.
func TestLimitSendsTermOnceAndGivesTheGrace(t *testing.T) {
	t.Parallel()

	for name, second := range map[string]secondEnd{
		"the limit alone":           {0, false},
		"a worker's stop after":     {stoppedLimit + 2*time.Second, false},
		"a worker's stop before":    {stoppedLimit - time.Second/4, false},
		"the worker's program ends": {stoppedLimit + 2*time.Second, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, second.run)
		})
	}
}

// run boots a process that ignores TERM, as the supervisor does, and has its
// limit and the second end come.
func (second secondEnd) run(t *testing.T) {
	process := newStubborn(0)
	life, worker := io.Pipe()
	stopping, machine := newHalt(), newEndingVM()
	attached := attach(life, func() {}, stopping.stop)
	records := limited(t, after(stoppedLimit), time.Time{})
	exit, over := newMainExit(), make(chan struct{})
	process.exit = sync.OnceFunc(func() { exit.report(137) })

	if !attached.start() {
		t.Fatal("the main process may not start")
	}

	watched := watchLimit(stopping, attached, records)

	if second.at != 0 {
		time.AfterFunc(second.at, func() {
			if second.gone {
				_ = worker.Close()
			} else {
				attached.endMain(stopping, workloads.DefaultTerminationGrace)
			}
		})
	}

	var plan boot

	plan.Managed, plan.Client = true, new(Client)
	err := plan.finish(newReception(), attached, stopping)(
		machine, process, exit, over, nil, func() error { return nil },
	)

	close(over)

	err = errors.Join(err, worker.Close(), watched())
	if err != nil || !machine.destroyed.Load() {
		t.Fatalf("the machine didn't end cleanly: %v", err)
	}

	first := stoppedLimit
	if second.at != 0 {
		first = min(first, second.at)
	}

	checkOneTERM(t, process.got, first, workloads.DefaultTerminationGrace)
}

// checkOneTERM wants one TERM within a second of first, and a KILL a grace
// period after it.
func checkOneTERM(t *testing.T, got []delivery, first, grace time.Duration) {
	t.Helper()

	if len(got) != 2 || got[0].name != signalTerminate || got[1].name != signalKill ||
		got[0].at < first || got[0].at > first+time.Second || got[1].at != got[0].at+grace {
		t.Errorf("signals %v; want TERM at %v and KILL %v later", got, first, grace)
	}
}

// Liveness: a TERM that didn't get to the process is due again.
func TestRefusedTermIsDueAgain(t *testing.T) {
	t.Parallel()

	process := newStubborn(1)
	send, soon := sender(process), time.Now().Add(time.Minute)

	first := send(signalTerminate, soon)
	second := send(signalTerminate, soon)
	third := send(signalTerminate, soon)

	if first || !second || !third || len(process.got) != 1 {
		t.Fatalf("sent %v, %v, %v, and %v got there", first, second, third, process.got)
	}
}

// bootable is the folder of a claimed instance with this deadline, ready for a
// supervisor.
func bootable(t *testing.T, deadline time.Time) string {
	t.Helper()

	provider, instance := claimedInstance(t, deadline)
	provider.Sockets = "sockets"

	claimedBootPlan(t, instance, provider.controlSocket(instance.Dir))

	return instance.Dir
}

// serveHere runs the supervisor's program in the current folder.
func serveHere(t *testing.T) (*endingVM, <-chan error, <-chan guestv1.SignalName) {
	t.Helper()

	input, err := os.Open("spec")
	if err != nil {
		t.Fatal(err)
	}

	oldInput := os.Stdin
	os.Stdin = input

	t.Cleanup(func() { os.Stdin = oldInput; _ = input.Close() })

	machine := newEndingVM()
	_, stopped, signaled := serveFixture(t, ".", machine)

	return machine, stopped, signaled
}

// Liveness: a supervisor ends its workload at the deadline of its receipt without
// a call from a worker, and records the deadline as the reason.
func TestSupervisorEndsItsWorkloadAtTheDeadline(t *testing.T) {
	requireUnixFixture(t)

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	deadline := after(3 * time.Second)
	t.Chdir(bootable(t, deadline))

	machine, stopped, signaled := serveHere(t)

	var got []guestv1.SignalName

	select {
	case name := <-signaled:
		got = append(got, name)
	case <-ctx.Done():
		t.Fatal("the workload outlived its deadline")
	}

	early := time.Now().Before(deadline)

	var err error

	select {
	case err = <-stopped:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	want := []guestv1.SignalName{signalTerminate}
	reason := storedCause(t, ".")

	if err != nil || early || !machine.destroyed.Load() || !slices.Equal(got, want) ||
		reason != workloads.DeadlineReason {
		t.Errorf("got %v, early %v, stored %q, %v", got, early, reason, err)
	}
}
