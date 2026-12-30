// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private main process protocol.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

const machineEnds = "machine ends"

// The end of the command that waits gets the main process TERM, then KILL. The
// guest gets each one every second until it takes it. A process that outlives
// both ends with its machine.
func TestDisconnect(t *testing.T) {
	t.Parallel()

	const never = time.Hour

	for name, test := range map[string]struct {
		takes, ends time.Duration // When the guest first takes a signal, and what that ends.
		silent      bool
		want        string
		after       time.Duration
	}{
		"ends by TERM":          {0, 0, false, "TERM", 0},
		"ends by HUP":           {0, 0, false, "HUP", 0},
		"ends by KILL":          {0, disconnectGrace, false, "TERM KILL", disconnectGrace},
		"terminal ends by KILL": {0, disconnectGrace, false, "HUP KILL", disconnectGrace},
		"outlives KILL":         {0, never, false, "TERM KILL off", disconnectGrace + killLimit},
		"refused at first": {
			2 * time.Second, 0, false, strings.Repeat("TERM ", 2) + "TERM", 2 * time.Second,
		},
		"always refused": {
			never, 0, false, strings.Repeat("TERM ", 10) + strings.Repeat("KILL ", 30) + "off",
			disconnectGrace + killLimit,
		},
		"no answer": {0, 0, true, "TERM KILL off", disconnectGrace + killLimit},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				sent := make(chan string, 64)
				life, lifeEnd := io.Pipe()
				ended := make(chan struct{})
				attached := attach(life, func() { t.Error("discarded") }, func() { sent <- "off" })
				attached.start()

				_ = lifeEnd.Close()
				start := time.Now()
				first := workload.Signal(strings.Fields(test.want)[0])

				attached.abandon(
					first,
					disconnectSender(sent, ended, start, test.takes, test.ends, test.silent),
					ended,
				)

				took := time.Since(start)

				time.Sleep(time.Minute) // Whatever still tries has given up by then.
				synctest.Wait()
				close(sent)

				var got []string
				for signal := range sent {
					got = append(got, signal)
				}

				if strings.Join(got, " ") != test.want || took != test.after {
					t.Fatalf("%v after %v", got, took)
				}
			})
		})
	}
}

func disconnectSender(
	sent chan<- string,
	ended chan<- struct{},
	start time.Time,
	takes, ends time.Duration,
	silent bool,
) sendFunc {
	return func(signal workload.Signal, deadline time.Time) bool {
		sent <- string(signal)

		if silent {
			time.Sleep(time.Until(deadline))
		}

		if silent || time.Since(start) < takes {
			return false
		}

		if time.Since(start) >= ends {
			close(ended)
		}

		return true
	}
}

// takesTerm sends to a guest that takes a signal once its main process has started,
// which ends the process.
func takesTerm(t *testing.T, starts <-chan time.Time, report func(int)) sendFunc {
	t.Helper()

	return func(signal workload.Signal, deadline time.Time) bool {
		select {
		case <-starts:
			if signal != workload.Terminate {
				t.Errorf("signal %s", signal)
			}

			report(0)

			return true
		case <-time.After(time.Until(deadline)):
			return false
		}
	}
}

// A command that goes before its main process starts leaves nothing to start. If it
// goes later, the process gets its signal once it runs, and a start that hangs ends
// with the machine. Only --rm deletes the disks of a workload that may have run.
func TestAbandonedRun(t *testing.T) {
	t.Parallel()

	const never = time.Hour

	for name, test := range map[string]struct {
		starts  time.Duration // Zero is before the command goes.
		early   bool          // The command goes before it could start anything.
		stopped time.Duration // When the machine ends.
	}{
		"before the start":     {starts: 0, early: true, stopped: 0},
		"during a slow start":  {starts: disconnectGrace / 2, early: false, stopped: disconnectGrace / 2},
		"after the start":      {starts: 0, early: false, stopped: 0},
		"during a stuck start": {starts: never, early: false, stopped: disconnectGrace + killLimit},
	} {
		for _, remove := range []bool{true, false} {
			t.Run(fmt.Sprint(name, ", --rm ", remove), func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					life, lifeEnd := io.Pipe()
					stopping, exit, over := newHalt(), newMainExit(), make(chan struct{})
					attached, discard := attachClient(life, Client{Remove: remove}, stopping)
					started := !test.early && attached.start()
					began := time.Now()
					dir := t.TempDir()

					go func() { _ = exit.keep(over, dir) }()
					go stopAfterExit(exit.tried, over, attached.gone, stopping.stop)

					go attached.abandon(
						workload.Terminate,
						takesTerm(t, time.After(test.starts), exit.report),
						exit.ended,
					)

					_ = lifeEnd.Close()

					took := awaitTestStop(stopping.stopped, began, never)

					close(over)

					synctest.Wait()

					wantCleanup := remove || test.early

					if took != test.stopped || started == test.early || attached.start() ||
						discard.Load() != wantCleanup || (stopping.forced.Err() != nil) != test.early {
						t.Fatalf("stopped after %v, want %v, started %v, delete %v, forced %v",
							took, test.stopped, started, discard.Load(), stopping.forced.Err())
					}

					time.Sleep(never) // Whatever still waits has given up by then.
				})
			})
		}
	}
}

func awaitTestStop(ctx context.Context, began time.Time, limit time.Duration) time.Duration {
	select {
	case <-ctx.Done():
	case <-time.After(limit):
	}

	return time.Since(began)
}

// silentGuest notes a signal, and never answers.
type silentGuest struct {
	standIn

	sent chan guestv1.SignalParams
}

func (g silentGuest) Signal(
	ctx context.Context, params guestv1.SignalParams,
) (guestv1.SignalResult, error) {
	g.sent <- params

	<-ctx.Done()

	return guestv1.SignalResult{}, errors.Join(ctx.Err())
}

// A signal goes to the main process's container, and has a time limit.
func TestSender(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		guest := silentGuest{guestThat(saves), make(chan guestv1.SignalParams, 1)}
		began := time.Now()
		taken := sender(guest)(workload.Kill, began.Add(killLimit))
		params := <-guest.sent

		if taken || time.Since(began) != killLimit || !isMainKill(params) {
			t.Fatalf("taken %v after %v: %+v", taken, time.Since(began), params)
		}
	})
}

// An exit code that has come by the end of the session is kept, always.
func TestMainExit(t *testing.T) {
	t.Parallel()

	provider, _ := localFolder(t)

	for code := range 100 {
		exit, over := newMainExit(), make(chan struct{})
		exit.report(code)
		close(over)

		keepErr := exit.keep(over, provider.Folder("one"))

		got, ended, err := provider.Exited("one")
		if got != code || !ended || errors.Join(keepErr, err) != nil {
			t.Fatalf("exit code %d, %v: %v, %v", got, ended, keepErr, err)
		}
	}

	over := make(chan struct{})
	close(over)

	err := newMainExit().keep(over, "/nowhere")
	if err != nil {
		t.Fatalf("without a code: %v", err)
	}
}

// A status that can't be written is written once there's space again. If the
// machine ends first, one last try is left. After that, the status is unknown.
func TestKeepExit(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"space again": "one exited 3 ;", machineEnds: "one lost - ;",
		"space at the end": "one exited 3 ;",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				provider, end := localFolder(t)
				dir := provider.Folder("one")
				kept, ended, tried := make(chan struct{}), make(chan struct{}), make(chan struct{})

				allow := func(mode os.FileMode) {
					err := os.Chmod(dir, mode)
					if err != nil {
						t.Fatal(err)
					}
				}

				allow(0o500) // Stands for a Mac without space on its disk.

				write := func() error { return recordExit(dir, 3) }

				go func() { defer close(kept); _ = keepExit(ended, write, tried) }()

				<-tried

				finishExitRetry(t, name, kept, ended, allow)

				<-kept
				allow(privateDir) // For the cleanup too.

				if name == machineEnds {
					end()
				}

				found, _, err := provider.List()
				if got := summarize(found); err != nil || got != want {
					t.Fatalf("list: %q, %v", got, err)
				}

				checkView(t, provider, want)
			})
		})
	}
}

func finishExitRetry(
	t *testing.T, name string, kept <-chan struct{}, ended chan<- struct{}, allow func(os.FileMode),
) {
	t.Helper()
	time.Sleep(time.Minute)

	select {
	case <-kept:
		t.Error("gave up")
	default:
	}

	if name != machineEnds {
		allow(privateDir)
	}

	if name != "space again" {
		close(ended)
	}
}

// faulty fails the step of one record while broken says so.
type faulty struct {
	record string
	step   atomicfile.Step
	broken atomic.Bool
}

// failingDisk is a disk that fails the step of this record.
func failingDisk(record string, step atomicfile.Step) *faulty {
	disk := new(faulty)
	disk.record, disk.step = record, step
	disk.broken.Store(true)

	return disk
}

func (f *faulty) writer() atomicfile.Writer {
	var writer atomicfile.Writer

	writer.Fail = func(step atomicfile.Step, path string) error {
		if f.broken.Load() && step == f.step && filepath.Base(path) == f.record {
			return errFull
		}

		return nil
	}

	return writer
}

// hooked is a session whose hooks a recorder watches.
type hooked struct {
	config supervisor.Config
	codes  []int
}

func watched(r *recorder) *hooked {
	var s hooked

	s.config.Exited = func(code int) { s.codes = append(s.codes, code) }
	r.watch(&s.config)

	return &s
}

// recorderOf opens the recorder of dir. It panics, because nilaway doesn't know
// that t.Fatal ends the test.
func recorderOf(dir string) *recorder {
	var (
		writer atomicfile.Writer
		answer claimed
	)

	answer.ManagedStart = aStart()

	// A boot follows the answer to a claim.
	_, err := os.Stat(filepath.Join(dir, attemptRecord))
	if errors.Is(err, os.ErrNotExist) {
		err = errors.Join(
			writeRecord(writer, dir, claimRecord, answer),
			writeRecord(writer, dir, attemptRecord, marked{ManagedStart: aStart(), Boot: "boot-1"}),
		)
	}

	if err != nil {
		panic(err)
	}

	r, err := openRecorder(dir)
	if err != nil || r == nil {
		panic(fmt.Sprintf("recorder of %s: %v", dir, err))
	}

	return r
}

// ticking is a host clock that's a second later at each look.
func ticking() func() time.Time {
	at := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)

	return func() time.Time {
		at = at.Add(time.Second)

		return at
	}
}

// steps are those of a write of a record.
func steps() []atomicfile.Step {
	return []atomicfile.Step{
		atomicfile.Write, atomicfile.Sync, atomicfile.Rename, atomicfile.SyncFolder,
	}
}

// Safety: a record with a step that failed isn't there, so the marker allows no
// creation and no report has a start time or an exit that isn't on the disk.
func TestRecorderSteps(t *testing.T) {
	t.Parallel()

	for _, step := range steps() {
		for _, record := range []string{markerRecord, startedRecord, finishedRecord} {
			t.Run(record+" "+string(step), func(t *testing.T) {
				t.Parallel()
				checkRecorderStep(t, failingDisk(record, step))
			})
		}
	}
}

func checkRecorderStep(t *testing.T, disk *faulty) {
	t.Helper()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)

	rec := recorderOf(dir)

	rec.writer, rec.now = disk.writer(), ticking()
	told := watched(rec)

	marked := told.config.Created()
	if (marked != nil) != (disk.record == markerRecord) {
		t.Fatalf("marker: %v", marked)
	}

	if marked != nil {
		if onlyStart(t, provider).Marker {
			t.Fatal("a marker is there after its write failed")
		}

		return // Nothing starts.
	}

	told.config.Exited(3)
	checkExitStep(t, provider, rec, disk)
}

// checkExitStep writes the exit while the disk fails, and again once it works.
func checkExitStep(t *testing.T, provider Provider, rec *recorder, disk *faulty) {
	t.Helper()

	first := rec.recordExit(3)
	broken := onlyStart(t, provider)

	hasStart := disk.record != startedRecord
	if !errors.Is(first, errFull) || broken.ExitCode != nil ||
		broken.StartedAt.IsZero() == hasStart {
		t.Fatalf("broken: %v, %+v", first, broken)
	}

	disk.broken.Store(false)

	err := rec.recordExit(3)
	after := onlyStart(t, provider)

	if err != nil || after.ExitCode == nil || *after.ExitCode != 3 ||
		!after.StartedAt.Equal(rec.startedAt) || !after.FinishedAt.After(after.StartedAt) {
		t.Fatalf("after: %v, %+v", err, after)
	}
}

// Liveness: a start time that can't be written is written once there's space
// again, or at the last try when the machine ends.
func TestKeepStart(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		spaceAfter, endsAfter time.Duration
		written               bool
	}{
		"room again":       {3 * followDelay, time.Minute, true},
		"space at the end": {time.Minute, time.Minute, true},
		"no space":         {time.Hour, time.Minute, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				provider := managedProvider(t)
				dir := managedFolder(t, provider, profileOwner)

				rec := recorderOf(dir)

				disk := failingDisk(startedRecord, atomicfile.Write)
				rec.writer = disk.writer()
				_ = rec.mark()

				over, done := make(chan struct{}), make(chan error, 1)

				go func() { done <- rec.keepStart(over) }()

				rec.ranNow()
				synctest.Wait() // The first try has failed.

				time.AfterFunc(test.spaceAfter, func() { disk.broken.Store(false) })
				time.Sleep(test.endsAfter)
				synctest.Wait()
				close(over)

				err := <-done
				if onlyStart(t, provider).StartedAt.IsZero() == test.written ||
					errors.Is(err, errFull) == test.written {
					t.Errorf("written: %t, %v", !test.written, err)
				}
			})
		})
	}
}

// Without a start, there's no start time to keep.
func TestKeepNoStart(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)

	rec := recorderOf(dir)

	over := make(chan struct{})
	close(over)

	err := rec.keepStart(over)
	if err != nil || !onlyStart(t, provider).StartedAt.IsZero() {
		t.Error("a start time without a start")
	}
}

// A command that ends at once has a start time, and a restart of the worker reads
// the same one.
func TestRecordedExit(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)

	rec := recorderOf(dir)

	rec.now = ticking()
	told := watched(rec)

	err := recordMain(dir, rec, func(exit mainExit, _ <-chan struct{}) error {
		told.config.Exited = exit.report
		rec.watch(&told.config)

		err := told.config.Created()
		told.config.Exited(3) // The exit comes before the answer to the start.
		told.config.Ran()

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	before := onlyStart(t, provider)

	var restarted Provider

	restarted.State, restarted.Managed = provider.State, true
	after := onlyStart(t, restarted)

	if before.StartedAt.IsZero() || !after.StartedAt.Equal(before.StartedAt) ||
		after.ExitCode == nil || *after.ExitCode != 3 || !after.Marker {
		t.Errorf("before %+v, after %+v", before, after)
	}
}

// records is a supervisor with a disk that fails now and then.
type records struct {
	dir      string
	provider Provider
	disk     faulty
	recorder *recorder
	told     *hooked

	tried, created bool
	first          time.Time // The start time that a report had first.
}

func (m *records) actions() map[string]func(*rapid.T) {
	return map[string]func(*rapid.T){
		// A session creates its container once, and gives up after an error.
		"create": func(*rapid.T) {
			if m.tried {
				return
			}

			m.tried = true
			m.created = m.told.config.Created() == nil
		},
		"answer": func(*rapid.T) {
			if m.created {
				m.told.config.Ran()
			}
		},
		"exit": func(*rapid.T) {
			if m.created {
				m.told.config.Exited(3)
			}
		},
		"write the start": func(*rapid.T) { _ = m.recorder.saveStart() },
		"write the exit":  func(*rapid.T) { _ = m.recorder.recordExit(3) },
		"fail": func(run *rapid.T) {
			m.disk.record = rapid.SampledFrom(
				[]string{markerRecord, startedRecord, finishedRecord},
			).Draw(run, "record")
			m.disk.step = rapid.SampledFrom(steps()).Draw(run, "step")
			m.disk.broken.Store(rapid.Bool().Draw(run, "broken"))
		},
	}
}

// broken names the rule that the folder breaks, if it breaks one.
func (m *records) broken(start worker.Folder) string {
	switch {
	case m.created && !start.Marker:
		return "created without a marker"
	case !m.first.IsZero() && !start.StartedAt.Equal(m.first):
		return "the start time changed"
	case start.ExitCode != nil && start.StartedAt.IsZero():
		return "an exit without its start time"
	case !start.StartedAt.IsZero() && !start.StartedAt.Equal(m.recorder.startedAt):
		return "not the first time"
	default:
		return ""
	}
}

// check looks at the folder as a worker does after a restart.
func (m *records) check(run *rapid.T) {
	found := m.provider.Starts(run.Context())
	if len(found.Unread) != 0 || len(found.Starts) != 1 {
		run.Fatalf("starts %+v, unread %v", found.Starts, found.Unread)
	}

	start := found.Starts[0]
	wrong := m.broken(start)

	if wrong != "" {
		run.Fatalf("%s: %+v", wrong, start)
	}

	m.first = start.StartedAt
}

// Safety: over any order of answers, exits, failures and restarts, the start time
// never changes, and a creation always has its marker.
func TestRecordOrders(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var model records

		model.provider = managedProvider(t)
		model.dir = managedFolder(t, model.provider, profileOwner)

		defer func() { removeAll(t, model.dir) }()

		rec := recorderOf(model.dir)

		rec.writer, rec.now = model.disk.writer(), ticking()
		model.recorder, model.told = rec, watched(rec)

		actions := model.actions()
		actions[""] = model.check
		run.Repeat(actions)
	})
}

// A supervisor of a local workload records nothing, and one from the server needs
// its start.
func TestRecorderKinds(t *testing.T) {
	t.Parallel()

	var plan boot

	err := openRecords(&plan, t.TempDir())
	told := watched(plan.records)

	if err != nil || plan.records != nil || told.config.Created != nil || told.config.Ran != nil {
		t.Fatalf("a local workload records: %+v, %v", plan.records, err)
	}
}

// A supervisor of a workload from the server boots nothing without its start.
func TestRecorderNeedsItsStart(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)

	for name, test := range map[string]struct {
		record string
		want   error
	}{
		"no start":      {"", errNoStart},
		"an empty one":  {"{}", errBadStart},
		"a damaged one": {"?", nil},
	} {
		remove(t, dir, startRecord)

		if test.record != "" {
			write(t, dir, startRecord, test.record)
		}

		r, err := openRecorder(dir)
		if r != nil || err == nil || test.want != nil && !errors.Is(err, test.want) {
			t.Errorf("%s: %v", name, err)
		}

		write(t, dir, startRecord, "")
	}
}

func removeAll(t *testing.T, dir string) {
	t.Helper()

	err := os.RemoveAll(dir)
	if err != nil {
		t.Error(err)
	}
}
