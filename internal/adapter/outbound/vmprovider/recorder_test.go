// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Writes the private folder records.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

// faulty fails the step of one record while broken says so.
type faulty struct {
	record string
	step   atomicfile.Step
	broken bool
}

func (f *faulty) writer() atomicfile.Writer {
	var writer atomicfile.Writer

	writer.Fail = func(step atomicfile.Step, path string) error {
		if f.broken && step == f.step && filepath.Base(path) == f.record {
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
				checkRecorderStep(t, &faulty{record: record, step: step, broken: true})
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

	marked := told.config.Creating()
	if (marked != nil) != (disk.record == markerRecord) {
		t.Fatalf("marker: %v", marked)
	}

	if marked != nil {
		if onlyStart(t, provider).Marker {
			t.Fatal("a marker is there after its write failed")
		}

		return // Nothing gets created.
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

	disk.broken = false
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

				disk := &faulty{record: startedRecord, step: atomicfile.Write, broken: true}
				rec.writer = disk.writer()
				_ = rec.mark()

				over, done := make(chan struct{}), make(chan struct{})

				go func() { defer close(done); rec.keepStart(over) }()

				rec.ranNow()
				synctest.Wait() // The first try has failed.

				time.AfterFunc(test.spaceAfter, func() { disk.broken = false })
				time.Sleep(test.endsAfter)
				synctest.Wait()
				close(over)
				<-done

				if onlyStart(t, provider).StartedAt.IsZero() == test.written {
					t.Errorf("written: %t", !test.written)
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
	rec.keepStart(over)

	if !onlyStart(t, provider).StartedAt.IsZero() {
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

		err := told.config.Creating()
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
			m.created = m.told.config.Creating() == nil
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
			m.disk.broken = rapid.Bool().Draw(run, "broken")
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

	local, err := plan.recorder(t.TempDir())
	told := watched(local)

	if err != nil || local != nil || told.config.Creating != nil || told.config.Ran != nil {
		t.Fatalf("local: %v, %v", local, err)
	}
}

// A supervisor of a workload from the server boots nothing without its start.
func TestRecorderNeedsItsStart(t *testing.T) {
	t.Parallel()

	var plan boot

	plan.Managed = true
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

		r, err := plan.recorder(dir)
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
