// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
)

const startCommit = "0123456789012345678901234567890123456789"

// sends is a guest whose patch is these parts, and then fails with err.
func sends(err error, parts ...string) func(context.Context, string, io.Writer) error {
	return func(_ context.Context, from string, out io.Writer) error {
		if from != startCommit {
			return errFull
		}

		for _, part := range parts {
			_, failed := io.WriteString(out, part)
			if failed != nil {
				return failed
			}
		}

		return err
	}
}

// takes is a guest that sends its patch after this long, unless it's told to end.
func takes(long time.Duration) func(context.Context, string, io.Writer) error {
	return func(ctx context.Context, _ string, out io.Writer) error {
		_, _ = io.WriteString(out, "a part")

		select {
		case <-time.After(long):
			return nil
		case <-ctx.Done():
			return errors.Join(ctx.Err())
		}
	}
}

// started returns the records of an instance that started from a commit.
func started(t *testing.T) *recorder {
	t.Helper()

	rec := recorderOf(managedFolder(t, managedProvider(t), profileOwner))
	watched(rec).Hydrated(startCommit)

	return rec
}

// wantPatch checks the record of the patch, and that the folder has the file of
// a whole patch and no other one of a patch.
func wantPatch(t *testing.T, rec *recorder, failure, patch string) {
	t.Helper()

	var got patchResult

	found, err := readRecord(rec.dir, patchRecord, &got)
	if err != nil || !found || got.ManagedInstance != rec.boot.ManagedInstance ||
		got.Failure != failure {
		t.Fatalf("the record %+v, %v, %v; want the failure %q", got, found, err, failure)
	}

	if failure == "" {
		wantWhole(t, rec.dir, got, patch)

		return
	}

	files := patchFiles(t, rec.dir)
	if got.Size != nil || got.Digest != "" || !slices.Equal(files, []string{patchRecord}) {
		t.Errorf("a failed patch has %+v and %v", got, files)
	}
}

// wantWhole checks the file of a patch, and that the record describes it.
func wantWhole(t *testing.T, dir string, got patchResult, patch string) {
	t.Helper()

	sum := sha256.Sum256([]byte(patch))
	if got.Size == nil || *got.Size != int64(len(patch)) ||
		got.Digest != "sha256:"+hex.EncodeToString(sum[:]) {
		t.Errorf("the record %+v doesn't describe the patch", got)
	}

	data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, patchFile)))
	if err != nil || string(data) != patch {
		t.Errorf("the patch has %d bytes, %v", len(data), err)
	}

	files := patchFiles(t, dir)
	if !slices.Equal(files, []string{patchFile, patchRecord}) {
		t.Errorf("the folder has %v", files)
	}
}

// patchFiles are the names in dir that are of a patch.
func patchFiles(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	var names []string

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), patchFile) {
			names = append(names, entry.Name())
		}
	}

	return names
}

// patchEnd is how an instance that started from a commit ends, and what its guest
// answers to the call for the patch.
type patchEnd struct {
	//exhaustruct:optional
	exit int // The main process's exit status, if it ends by itself.
	//exhaustruct:optional
	stop bool // A stop with a grace period of 10 s ends it.
	//exhaustruct:optional
	limit time.Duration // Its deadline ends it. Zero is none.
	guest func(context.Context, string, io.Writer) error
	//exhaustruct:optional
	failure string
	//exhaustruct:optional
	patch string
}

// patchEnds has a row for each outcome of a launch that the supervisor decides.
func patchEnds() map[string]patchEnd {
	const diff = "diff --git a/a b/a\n"

	missing, tooLarge := workloads.PatchMissingReason, workloads.PatchTooLargeReason
	most := strings.Repeat("p", workloads.MaxPatch)

	return map[string]patchEnd{
		"success":                {guest: sends(nil, diff), patch: diff},
		"success with no change": {guest: sends(nil), patch: ""},
		"failure":                {exit: 1, guest: sends(nil, diff), patch: diff},
		"stopped":                {stop: true, guest: sends(nil, diff), patch: diff},
		// The main process ignores TERM, so its KILL comes after the 10 s of grace.
		// The stop has 5 s more, and keeps 3 s of them for the save.
		"a stop, just in time": {stop: true, guest: takes(time.Second), patch: "a part"},
		"a stop that's over":   {stop: true, guest: takes(3 * time.Second), failure: missing},
		"the time limit":       {limit: time.Hour, guest: sends(nil, diff), patch: diff},
		"the largest patch":    {guest: sends(nil, most), patch: most},
		"too large":            {guest: sends(nil, most, "p"), failure: tooLarge},
		"too large, and the guest hides it": {
			guest: func(ctx context.Context, from string, out io.Writer) error {
				_ = sends(nil, most, "p")(ctx, from, out)

				return nil
			},
			failure: tooLarge,
		},
		"a broken transfer": {guest: sends(io.ErrUnexpectedEOF, diff), failure: missing},
		"a refusal of the proxy": {
			guest: sends(workloads.ErrPatchTooLarge), failure: tooLarge,
		},
		"a guest that hangs": {guest: takes(time.Hour), failure: missing},
		"a patch after its minute": {
			guest: func(_ context.Context, _ string, out io.Writer) error {
				time.Sleep(workloads.PatchLimit + time.Second) // It doesn't heed its context.

				_, err := io.WriteString(out, diff)

				return errors.Join(err)
			},
			failure: missing,
		},
	}
}

// Safety: at every end of an instance that started from a commit, a whole patch
// within the limits is in its folder, or no part of one, and the record says
// which. The guest makes it after the main process's end and before its shutdown.
func TestPatchAtEveryEnd(t *testing.T) {
	t.Parallel()

	for name, end := range patchEnds() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, end.run)
		})
	}
}

func (end patchEnd) run(t *testing.T) {
	var ran []string

	rec := started(t)
	stopping, machine := newHalt(), newEndingVM()
	exit, over := newMainExit(), make(chan struct{})
	life, worker := io.Pipe()
	attached := attach(life, func() {}, stopping.stop)
	process := newStubborn(0)
	process.exit = func() {
		ran = append(ran, "exit")

		exit.report(137)
	}
	process.patch = func(ctx context.Context, from string, out io.Writer) error {
		ran = append(ran, "patch")

		return end.guest(ctx, from, out)
	}
	process.save = func(context.Context) error {
		ran = append(ran, "save")

		return nil
	}

	attached.start()
	defer end.bringAbout(attached, rec, stopping, func() {
		ran = append(ran, "exit")

		exit.report(end.exit)
		stopping.stop()
	})()

	var plan boot

	plan.Managed, plan.records = true, rec
	err := plan.finish(newReception(), attached, stopping)(
		machine, process, exit, over, nil, func() error { return nil },
	)

	close(over)

	err = errors.Join(err, worker.Close())
	if err != nil || !slices.Equal(ran, []string{"exit", "patch", "save"}) {
		t.Errorf("ran %v, %v", ran, err)
	}

	wantPatch(t, rec, end.failure, end.patch)
	time.Sleep(time.Minute) // A stop's timer may still be there.
}

// bringAbout has the main process end as the row says: by a stop, by its limit,
// or by itself, with ended. It returns what cleans up.
func (end patchEnd) bringAbout(
	attached attachment, rec *recorder, stopping *halt, ended func(),
) func() {
	switch {
	case end.stop:
		host, client := net.Pipe()

		rec.worker, rec.run = "its-worker", 1

		go func() {
			_, _ = io.WriteString(client, `{"worker":"its-worker","run":1,"grace":10}`)
			_, _ = io.Copy(io.Discard, client)
		}()

		go takeGraceful(host, attached, rec, stopping)

		return func() { _ = client.Close() }
	case end.limit != 0:
		time.AfterFunc(end.limit, func() {
			attached.endMain(stopping, workloads.DefaultTerminationGrace)
		})
	default:
		time.AfterFunc(time.Second, ended)
	}

	return func() {}
}

// timedOut is a supervisor with a socket whose workload is at its deadline. Only
// KILL ends its command, and its patch takes five seconds.
type timedOut struct {
	supervised

	patching chan struct{} // Closes when the guest is asked for the patch.
	ended    chan error    // Gets how the supervisor ended.
	stopped  chan error    // Gets what the worker's stop returned.
}

// runToDeadline starts such a supervisor, whose worker waits slack past a stop.
func runToDeadline(t *testing.T, sockets string, slack time.Duration) timedOut {
	t.Helper()

	run := timedOut{
		supervised: superviseUntil(t, after(time.Second), sockets),
		patching:   make(chan struct{}),
		ended:      make(chan error, 1), stopped: make(chan error, 1),
	}
	run.provider.slack = slack
	watched(run.records).Hydrated(startCommit)

	exit, over := newMainExit(), make(chan struct{})
	machine, process := newEndingVM(), newStubborn(0)
	process.exit = sync.OnceFunc(func() { exit.report(137) })
	process.patch = func(ctx context.Context, from string, out io.Writer) error {
		close(run.patching)

		return takes(5*time.Second)(ctx, from, out)
	}
	process.save = func(context.Context) error {
		machine.exited <- workloads.VMExit{Status: 0, Reason: workloads.VMStopped}

		return nil
	}

	var (
		plan     boot
		attached attachment
	)

	plan.Managed, plan.records = true, run.records
	finish := plan.finish(newReception(), attached, run.stopping)

	go func() {
		limited := watchLimit(run.stopping, attached, run.records)
		err := finish(machine, process, exit, over, nil, func() error { return nil })

		close(over)
		run.ends()

		run.ended <- errors.Join(err, limited())
	}()

	return run
}

// look is a worker that looks at its folders each second, and stops the instance
// once a reason to end it is stored.
func (run timedOut) look(ctx context.Context) {
	for ctx.Err() == nil {
		for _, instance := range run.provider.Instances(ctx).Instances {
			if instance.Cause != nil && instance.Held {
				run.stopped <- run.provider.Stop(ctx, instance, 3, instance.Cause.Grace)

				return
			}
		}

		time.Sleep(followDelay)
	}

	run.stopped <- errors.Join(ctx.Err())
}

// Liveness: after a time limit, a command that uses all its grace and a patch of
// five seconds leave a whole patch, with a worker that runs. Safety: a stop that
// somebody asks for meanwhile still ends the instance within that stop's time.
func TestPatchAfterALimitWithAWorker(t *testing.T) {
	t.Chdir(t.TempDir())

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	// A worker that gives the patch no time of its own gives up before it's there.
	alone, asked := runToDeadline(t, "alone", time.Second), runToDeadline(t, "asked", 0)

	go alone.look(ctx)
	go asked.look(ctx)

	select {
	case <-asked.patching:
	case <-ctx.Done():
		t.Fatal("no patch was asked for")
	}

	instance := onlyInstance(t, asked.provider)
	instance.Cause = &workloads.Cause{
		Reason: workloads.StoppedReason, At: time.Now(), Grace: time.Second,
	}
	began := time.Now()
	err := asked.provider.Stop(ctx, instance, 3, instance.Cause.Grace)

	if took := time.Since(began); err != nil || took > instance.Cause.Grace+stopSlack {
		t.Errorf("the stop that was asked for took %v, %v", took, err)
	}

	for name, run := range map[string]timedOut{"alone": alone, "asked": asked} {
		err = errors.Join(<-run.stopped, <-run.ended)
		if err != nil || storedCause(t, run.instance.Dir) != workloads.DeadlineReason {
			t.Errorf("%s: %v", name, err)
		}
	}

	wantPatch(t, alone.records, "", "a part")
	wantPatch(t, asked.records, workloads.PatchMissingReason, "")
}

// Safety: a patch that no guest can be asked for is recorded as missing, and so
// is one of a boot that failed after the workspace got its files.
func TestPatchWithoutAGuest(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(*recorder, *halt){
		"a kill": func(rec *recorder, stopping *halt) {
			stopping.request(true, nil)
			rec.takePatch(stopping, guestThat(saves), io.Discard)
		},
		"a stop that's over": func(rec *recorder, stopping *halt) {
			stopping.lapse()
			rec.takePatch(stopping, guestThat(saves), io.Discard)
		},
		"a boot that failed": func(rec *recorder, _ *halt) {
			_ = recordMain(rec, func(mainExit, <-chan struct{}) error { return errGone })
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			rec := started(t)
			end(rec, newHalt())
			wantPatch(t, rec, workloads.PatchMissingReason, "")
		})
	}
}

// An instance without a start commit gets neither file, and there's one record.
func TestPatchOnlyOfACommitAndOnce(t *testing.T) {
	t.Parallel()

	rec := recorderOf(managedFolder(t, managedProvider(t), profileOwner))
	rec.takePatch(newHalt(), guestThat(saves), io.Discard)
	rec.missPatch(io.Discard)

	if files := patchFiles(t, rec.dir); len(files) != 0 {
		t.Errorf("without a commit, the folder has %v", files)
	}

	rec = started(t)
	rec.takePatch(newHalt(), guestThat(saves), io.Discard)
	rec.missPatch(io.Discard)
	wantPatch(t, rec, "", "")

	data, err := os.ReadFile(filepath.Clean(filepath.Join(rec.dir, patchRecord)))
	if err != nil || !strings.Contains(string(data), `"size":0,"digest":"sha256:`) {
		t.Errorf("the record of an empty patch is %s, %v", data, err)
	}
}

// Safety: a patch whose folder doesn't sync, as the record would then lose it, isn't there.
func TestPatchThatMayNotLast(t *testing.T) {
	t.Parallel()

	rec := started(t)
	rec.writer.Fail = func(step atomicfile.Step, path string) error {
		if step == atomicfile.SyncFolder && filepath.Base(path) == patchFile {
			return errFull
		}

		return nil
	}
	rec.takePatch(newHalt(), guestThat(saves), io.Discard)
	wantPatch(t, rec, workloads.PatchMissingReason, "")
}

func TestPatchIsPrivate(t *testing.T) {
	needsUnix(t, "a file's mode doesn't say who reads it")
	t.Parallel()

	rec := started(t)
	rec.takePatch(newHalt(), guestThat(saves), io.Discard)

	info, err := os.Lstat(filepath.Join(rec.dir, patchFile))
	if err != nil || info.Mode() != 0o600 {
		t.Errorf("the patch is %v, %v", info, err)
	}
}
