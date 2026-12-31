// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
)

type faulty struct {
	record string
	step   atomicfile.Step
	broken atomic.Bool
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

func recorderOf(dir string) *recorder {
	var record intent

	_, _ = readRecord(dir, startRecord, &record)

	var writer atomicfile.Writer

	var claim claimed

	claim.ManagedStart = record.ManagedStart
	claim.Control, claim.Run, claim.ClaimedAt = 1, 1, time.Unix(50, 0).UTC()

	err := errors.Join(
		writeRecord(writer, dir, claimRecord, claim),
		writeRecord(writer, dir, attemptRecord, marked{
			ManagedStart: record.ManagedStart,
			Boot:         "b",
		}),
	)
	if err != nil {
		panic(err)
	}

	rec, err := openRecorder(dir)
	if err != nil {
		panic(err)
	}

	return rec
}

func ticking() func() time.Time {
	var count atomic.Int64

	return func() time.Time {
		return time.Unix(100+count.Add(1), 0).UTC()
	}
}

func watched(rec *recorder) *Boot {
	cfg := new(Boot)
	cfg.Exited = func(int) {}
	rec.watch(cfg)

	return cfg
}

func TestLinkedFolder(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	link := filepath.Join(provider.State, "link")

	err := os.Symlink(t.TempDir(), link)
	if err != nil {
		t.Fatal(err)
	}

	found := provider.Starts(t.Context())
	if len(found.Unread) != 1 || !errors.Is(found.Unread[0], errNotAFolder) {
		t.Errorf("starts %+v, unread %v", found.Starts, found.Unread)
	}
}

func TestUnreadableFolderOfWorkloads(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	provider.State = filepath.Join(provider.State, "file")

	found := provider.Starts(t.Context())
	if len(found.Unread) != 0 {
		t.Errorf("without the folder: %v", found.Unread)
	}

	err := os.WriteFile(provider.State, nil, privateFile)
	if err != nil {
		t.Fatal(err)
	}

	found = provider.Starts(t.Context())
	if len(found.Unread) != 1 {
		t.Errorf("with a file in its place: %v", found.Unread)
	}
}

func TestStarts(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	held := managedFolder(t, provider, "held")
	hold(t, held)

	making := managedFolder(t, provider, "making")
	remove(t, making, "spec")
	hold(t, making)

	lost := managedFolder(t, provider, "lost")
	write(t, lost, ".new-half", `{"sta`)
	done := managedFolder(t, provider, "done")
	record := `{"start":"workload_start_01kc000000e008000000000001","reservation":2,"attempt":1,"answer":"ended"}`
	write(t, done, answerRecord, record)
	write(t, provider.State, "one.failed.log", "")

	err := os.Mkdir(provider.Folder("young"), privateDir)
	if err != nil {
		t.Fatal(err)
	}

	found := provider.Starts(t.Context())
	got := map[string]workloads.Folder{}

	for _, start := range found.Starts {
		got[start.Dir] = start
	}

	want := func(dir, workloadID string, isHeld, gone bool, answer string) workloads.Folder {
		var folder workloads.Folder

		folder.Dir, folder.WorkloadID, folder.StartID = dir, workloadID, aStart().Start
		folder.Reservation, folder.Held, folder.Gone, folder.Answer = 2, isHeld, gone, answer

		return folder
	}

	makingWant := want(making, "making", true, false, "")
	makingWant.Unclaimed = true

	expected := map[string]workloads.Folder{
		held:   want(held, "held", true, false, ""),
		making: makingWant,
		lost:   want(lost, "lost", false, true, ""),
		done:   want(done, "done", false, true, domain.EndedAnswer),
	}
	if len(found.Unread) != 0 || !maps.Equal(got, expected) {
		t.Errorf("starts %+v, unread %v", got, found.Unread)
	}
}

func TestContradictingRecords(t *testing.T) {
	t.Parallel()

	const (
		start  = `{"start":"workload_start_01kc000000e008000000000001","reservation":2,"attempt":1,`
		moment = `"at":"2026-12-29T00:00:00Z"}`
	)

	good := map[string]string{
		markerRecord:   start + `"boot":"a"}`,
		startedRecord:  start + `"boot":"a",` + moment,
		finishedRecord: start + `"boot":"a","code":3,` + moment,
	}

	for name, test := range map[string]struct {
		record, data string
		want         int
	}{
		"all good":           {markerRecord, good[markerRecord], 0},
		"another boot":       {finishedRecord, start + `"boot":"b","code":3,` + moment, 1},
		"an impossible code": {finishedRecord, start + `"boot":"a","code":256,` + moment, 1},
		"an exit of no time": {finishedRecord, start + `"boot":"a","code":3}`, 1},
		"an exit of nothing": {finishedRecord, start + `"boot":"a",` + moment, 1},
		"a lost exit":        {finishedRecord, start + `"boot":"a","lost":true,` + moment, 0},
		"a lost exit status": {finishedRecord, start + `"boot":"a","lost":true,"code":0,` + moment, 1},
		"a start of no time": {startedRecord, start + `"boot":"a"}`, 1},
		"a start of another": {startedRecord, start + `"boot":"b",` + moment, 1},
		"no boot record":     {bootRecord, "", 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider := managedProvider(t)
			dir := managedFolder(t, provider, profileOwner)

			for record, data := range good {
				write(t, dir, record, data)
			}

			if test.record == bootRecord {
				remove(t, dir, bootRecord)
				hold(t, dir)
			} else {
				write(t, dir, test.record, test.data)
			}

			found := provider.Starts(t.Context())
			if len(found.Unread) != test.want || len(found.Starts) != 1-test.want {
				t.Errorf("starts %+v, unread %v", found.Starts, found.Unread)
			}
		})
	}
}

func TestCause(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)
	old := onlyStart(t, provider)
	old.Reservation++

	stopped := workloads.Cause{
		Reason: workloads.StoppedReason,
		At:     time.Unix(10, 0).UTC(),
		Grace:  time.Second,
	}
	later := workloads.Cause{Reason: workloads.DeadlineReason, At: time.Unix(20, 0).UTC(), Grace: 0}

	if !errors.Is(provider.Cause(old, stopped), errOtherStart) ||
		!errors.Is(provider.Stop(t.Context(), old, workloads.Terminate, 0), errOtherStart) {
		t.Error("another reservation got through")
	}

	start := onlyStart(t, provider)
	err := errors.Join(provider.Cause(start, stopped), provider.Cause(start, later),
		provider.Stop(t.Context(), start, workloads.Terminate, 0))
	got := onlyStart(t, provider).Cause

	if err != nil || got == nil || *got != stopped {
		t.Errorf("%v: %+v in %s", err, got, dir)
	}
}

// Safety: a later stop only shortens the grace of a stop. The time and the signal
// of the first one stay, and no other reason changes.
func TestCauseShorterStop(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	managedFolder(t, provider, profileOwner)
	start := onlyStart(t, provider)

	first := workloads.Cause{
		Reason: workloads.StoppedReason, At: time.Unix(10, 0).UTC(),
		Signal: workloads.Interrupt, Grace: 10 * time.Second,
	}
	second := workloads.Cause{
		Reason: workloads.StoppedReason, At: time.Unix(20, 0).UTC(),
		Signal: workloads.Terminate, Grace: 0,
	}
	longer := second
	longer.Grace = time.Minute

	err := errors.Join(provider.Cause(start, first), provider.Cause(start, longer))
	if got := onlyStart(t, provider).Cause; err != nil || got == nil || *got != first {
		t.Fatalf("after a longer stop: %+v, %v", got, err)
	}

	want := first
	want.Grace = 0

	err = provider.Cause(start, second)
	if got := onlyStart(t, provider).Cause; err != nil || got == nil || *got != want {
		t.Errorf("after a shorter stop: %+v, %v", got, err)
	}
}

func TestOtherKind(t *testing.T) {
	t.Parallel()

	for opcode, ofManaged := range map[byte]bool{'K': false, 'S': false, graceOp: true} {
		if otherKind(opcode, ofManaged) || !otherKind(opcode, !ofManaged) {
			t.Errorf("%c isn't only for managed = %t", opcode, ofManaged)
		}
	}

	if otherKind(control.CommandOp, true) || otherKind(control.CommandOp, false) {
		t.Error("a command is for both kinds")
	}
}

type recordModel struct {
	provider       Provider
	rec            *recorder
	cfg            *Boot
	disk           faulty
	tried, created bool
	first          time.Time
}

func (m *recordModel) broken(start workloads.Folder) string {
	switch {
	case m.created && !start.Marker:
		return "created without a marker"
	case !m.first.IsZero() && !start.StartedAt.Equal(m.first):
		return "the start time changed"
	case start.ExitCode != nil && start.StartedAt.IsZero():
		return "an exit without its start time"
	case !start.StartedAt.IsZero() && !start.StartedAt.Equal(m.rec.startedAt):
		return "not the first time"
	default:
		return ""
	}
}

func (m *recordModel) check(run *rapid.T) {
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

func (m *recordModel) actions() map[string]func(*rapid.T) {
	return map[string]func(*rapid.T){
		"create": func(*rapid.T) {
			if m.tried {
				return
			}

			m.tried = true
			m.created = m.cfg.Created() == nil
		},
		"answer": func(*rapid.T) {
			if m.created {
				m.cfg.Ran()
			}
		},
		"exit": func(*rapid.T) {
			if m.created {
				m.cfg.Exited(3)
			}
		},
		"write the start": func(*rapid.T) { _ = m.rec.saveStart() },
		"write the exit":  func(*rapid.T) { _ = m.rec.recordExit(3) },
		"fail": func(run *rapid.T) {
			m.disk.record = rapid.SampledFrom(
				[]string{markerRecord, startedRecord, finishedRecord},
			).Draw(run, "record")
			m.disk.step = rapid.SampledFrom(steps()).Draw(run, "step")
			m.disk.broken.Store(rapid.Bool().Draw(run, "broken"))
		},
		"": m.check,
	}
}

func TestRecordOrders(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var model recordModel

		model.provider = managedProvider(t)
		dir := managedFolder(t, model.provider, profileOwner)
		model.rec = recorderOf(dir)
		model.rec.writer, model.rec.now = model.disk.writer(), ticking()
		model.cfg = watched(model.rec)

		run.Repeat(model.actions())
	})
}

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

func TestOrphanedExit(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)
	rec, gone := recorderOf(dir), make(chan struct{})
	rec.orphanedBy(gone)
	cfg := watched(rec)
	err := cfg.Created()

	close(gone)
	rec.exitedNow()

	var finished exitRecord

	err = errors.Join(err, rec.recordExit(137))
	_, readErr := readRecord(dir, finishedRecord, &finished)

	if errors.Join(err, readErr) != nil || !finished.Lost || finished.Code != nil ||
		finished.At.IsZero() || ranToEnd(dir) {
		t.Errorf("%v, finished %+v", errors.Join(err, readErr), finished)
	}

	(*recorder)(nil).orphanedBy(gone)
}

func TestRecorderClaim(t *testing.T) {
	t.Parallel()

	deadline := time.Now().Add(time.Hour).UTC().Round(0)
	provider, start := claimedStart(t, deadline)
	rec := recorderOf(start.Dir)

	answer := aReceipt(deadline)
	answer.Receipt.LLMProfile = fixtureProfile

	record, _ := claimedOf(rec.boot.ManagedStart, answer)

	err := writeRecord(provider.records, start.Dir, claimRecord, record)
	if err != nil {
		t.Fatal(err)
	}

	rec.worker = "worker_01kc000000e008000000000001"

	got, receipt, err := rec.claim()
	if err != nil || got.StartID != start.StartID || got.Reservation != start.Reservation ||
		got.WorkerID != rec.worker || got.Run != 1 || receipt.Run != got.Run ||
		!receipt.Deadline.Equal(deadline) || receipt.LLMProfile != fixtureProfile {
		t.Errorf("claim = %+v, receipt = %+v, err = %v", got, receipt, err)
	}
}

func TestRecorderExitBeforeStart(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)
	rec := recorderOf(dir)
	rec.now = ticking()

	err := recordMain(rec, func(exit mainExit, _ <-chan struct{}) error {
		var cfg Boot

		cfg.Exited = exit.report
		rec.watch(&cfg)

		err := cfg.Created()
		cfg.Exited(3)
		cfg.Ran()

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	after := onlyStart(t, provider)
	if after.StartedAt.IsZero() || after.ExitCode == nil || *after.ExitCode != 3 || !after.Marker {
		t.Errorf("after %+v", after)
	}
}
