// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Damage a disk under its private names.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"oras.land/oras-go/v2/errdef"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

func TestPrepareDisksTogether(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	var group sync.WaitGroup

	failures := make([]error, 8)

	for i := range failures {
		group.Go(func() { failures[i] = PrepareDisks(dir) })
	}

	group.Wait()

	made := errors.Join(failures...)
	for _, name := range []string{"scratch", workspaceDisk} {
		info, err := os.Stat(filepath.Join(dir, name))
		if made != nil || err != nil || info == nil ||
			info.Size() != diskSize || info.Mode().Perm() != privateFile {
			t.Fatalf("%s: %v, %v", name, info, err)
		}
	}
}

// A disk that is neither an ext4 file system nor empty and marked new is
// refused, and left as it was.
func TestDamagedDiskRefused(t *testing.T) {
	t.Parallel()

	data := bytes.Repeat([]byte("x"), 4096)

	for name, test := range map[string]struct {
		data   []byte
		marked bool
	}{
		"data":             {data, false},
		"marked data":      {data, true},
		"marked late data": {append(make([]byte, 3<<20), 'x'), true},
		"unmarked zeros":   {make([]byte, 4096), false},
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, workspaceDisk)

		err := os.WriteFile(path, test.data, privateFile)
		if test.marked {
			err = errors.Join(err, os.WriteFile(path+newMark, nil, privateFile))
		}

		err = errors.Join(err, PrepareDisks(dir))
		if !errors.Is(err, errDamaged) {
			t.Fatalf("%s: %v", name, err)
		}

		//nolint:gosec // The disk is inside the test temporary directory.
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(after, test.data) {
			t.Fatalf("%s changed: %v", name, err)
		}
	}
}

// writeLate puts data into the last megabyte of a disk.
func writeLate(t *testing.T, path string) {
	t.Helper()

	//nolint:gosec // The disk is inside the test temporary directory.
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}

	_, err = file.WriteAt([]byte("x"), diskSize-1<<19)

	err = errors.Join(err, file.Close())
	if err != nil {
		t.Fatal(err)
	}
}

// The guest formats the scratch disk, so data in its last megabyte counts too.
func TestScratchWithDataRefused(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, scratchDisk)

	err := PrepareDisks(dir)
	if err != nil {
		t.Fatal(err)
	}

	got, err := scratchArgument(path)
	if err != nil || got != " afakt.scratch.blank=1" {
		t.Fatalf("an empty disk: %q, %v", got, err)
	}

	writeLate(t, path)

	got, err = scratchArgument(path)
	if got != "" || !errors.Is(err, errScratch) {
		t.Fatalf("a disk with data: %q, %v", got, err)
	}

	got, err = scratchArgument(filepath.Join(dir, "absent"))
	if got != "" || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("no disk: %q, %v", got, err)
	}
}

// Only a workload with a blank disk marked new gets the script.
func TestFirstBootGate(t *testing.T) {
	t.Parallel()

	var plan boot

	plan.Templates = t.TempDir()
	path := filepath.Join(plan.Templates, workspaceDisk)
	made := PrepareDisks(plan.Templates)
	local, localErr := plan.firstBoot("panic=1", path)

	used := filepath.Join(t.TempDir(), "used")
	wrote := os.WriteFile(used, append(make([]byte, 3<<20), 'x'), privateFile)
	written, writtenErr := plan.firstBoot("", used)
	_, missingErr := plan.firstBoot("", used+"-missing")

	removed := os.Remove(path + newMark)
	unmarked, unmarkedErr := plan.firstBoot("", path)

	err := errors.Join(made, localErr, wrote, writtenErr, removed, unmarkedErr)
	// The script runs again after a restart, and nobody can answer on a console.
	if err != nil || local != "panic=1"+supervisor.FirstBoot ||
		!strings.Contains(local, "mkfs.ext4 -qF -J size=64 ") {
		t.Fatal(err, local)
	}

	if written != "" || unmarked != "" {
		t.Fatal(written != "", unmarked != "")
	}

	if !errors.Is(missingErr, os.ErrNotExist) {
		t.Fatal(missingErr)
	}
}

func TestCommandLinePrintable(t *testing.T) {
	t.Parallel()

	_, script, _ := strings.Cut(supervisor.FirstBoot, ` sh -c "`)
	check := exec.CommandContext(t.Context(), "/bin/sh", "-n")
	check.Stdin = strings.NewReader(strings.TrimSuffix(script, `"`))

	out, err := check.CombinedOutput()
	if err != nil || script == "" {
		t.Fatalf("first boot script: %v, %s", err, out)
	}

	var plan boot

	plan.Templates = t.TempDir()

	err = PrepareDisks(plan.Templates)
	if err != nil {
		t.Fatal(err)
	}

	disk := filepath.Join(plan.Templates, workspaceDisk)

	rapid.Check(t, func(draw *rapid.T) {
		size := rapid.Int64Range(diskSize, workload.MaxDiskSize)
		scratch, work := size.Draw(draw, "scratch"), size.Draw(draw, "work")

		args := fmt.Sprintf("panic=1 afakt.scratch=%d afakt.work=%d", scratch, work)
		line, err := plan.firstBoot(args, disk)

		if err != nil || !strings.HasSuffix(line, supervisor.FirstBoot) ||
			strings.ContainsFunc(line, func(r rune) bool { return r < ' ' || r > '~' }) {
			draw.Fatalf("kernel command line: %q, %v", line, err)
		}
	})
}

// anIntent is what a worker means to claim of the workload of profileOwner.
func anIntent() worker.Intent {
	var intent worker.Intent

	intent.StartID, intent.Reservation = aStartID, aStart().Reservation
	intent.WorkerID = "worker_01kc000000e008000000000001"
	intent.WorkloadID, intent.Image = profileOwner, fixtureImage
	_, intent.ImageDigest, _ = strings.Cut(fixtureImage, "@")
	intent.VCPUs, intent.Memory = 1, "1GiB"
	intent.WorkspaceBytes, intent.ScratchBytes = workload.MinDiskSize, workload.MinDiskSize

	return intent
}

// aReceipt is the server's answer that lets a start boot until deadline.
func aReceipt(deadline time.Time) worker.ClaimAnswer {
	var answer worker.ClaimAnswer

	answer.Receipt.Control, answer.Receipt.Run = 1, 1
	answer.Receipt.ClaimedAt = time.Now().UTC().Round(0)
	answer.Receipt.Deadline = deadline
	answer.Command = []string{"make"}

	return answer
}

// Safety: a claim has one intent, an intent without a receipt makes way for a
// later reservation, and one with a receipt never does.
func TestIntend(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	first := anIntent()
	later := first
	later.Reservation++

	err := errors.Join(provider.Intend(first), provider.Intend(first))
	checkIntent(t, err, onlyStart(t, provider))

	err = provider.Intend(later)
	replaced := onlyStart(t, provider)

	if err != nil || replaced.Reservation != later.Reservation {
		t.Fatalf("replaced: %v, %+v", err, replaced)
	}

	err = provider.Received(replaced, aReceipt(time.Time{}))
	if err != nil || !errors.Is(provider.Intend(first), errOtherStart) {
		t.Fatalf("an intent over a receipt: %v", err)
	}

	got := onlyStart(t, provider)
	if got.Reservation != later.Reservation || got.Unclaimed || !got.Unbooted {
		t.Errorf("after the receipt: %+v", got)
	}
}

// checkIntent wants a folder that waits for the answer to its claim.
func checkIntent(t *testing.T, err error, start worker.Folder) {
	t.Helper()

	if err != nil || !start.Unclaimed || !start.Waits() || !start.TakesRoom() ||
		start.WorkloadID != profileOwner {
		t.Fatalf("intent: %v, %+v", err, start)
	}
}

// Safety: a repeated answer never changes the stored deadline.
func TestReceivedKeepsDeadline(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	deadline := time.Now().Add(time.Hour).UTC().Round(0)

	err := errors.Join(provider.Intend(anIntent()))
	start := onlyStart(t, provider)
	err = errors.Join(err, provider.Received(start, aReceipt(deadline)),
		provider.Received(start, aReceipt(deadline)))
	other := provider.Received(start, aReceipt(deadline.Add(time.Second)))

	var stored claimed

	_, readErr := readRecord(start.Dir, claimRecord, &stored)

	if err != nil || readErr != nil || !errors.Is(other, errOtherReceipt) ||
		!stored.Deadline.Equal(deadline) {
		t.Errorf("%v, %v, %v, deadline %s", err, readErr, other, stored.Deadline)
	}
}

// Safety: a receipt with a stop, and a start that has ended, store the reason to
// end, so that nothing boots.
func TestReceivedEnds(t *testing.T) {
	t.Parallel()

	stopped := aReceipt(time.Time{})
	stopped.Receipt.Stopped = true

	ended := func(outcome, reason string) worker.ClaimAnswer {
		var answer worker.ClaimAnswer

		answer.Ended = &worker.Disposition{Outcome: outcome, Reason: reason}

		return answer
	}

	for name, test := range map[string]struct {
		answer worker.ClaimAnswer
		reason string
	}{
		"a stop":        {stopped, worker.StoppedReason},
		"stopped early": {ended(worker.Stopped, ""), worker.StoppedReason},
		"no worker":     {ended(worker.Failed, "no-worker-fits"), "no-worker-fits"},
		"without words": {ended(worker.Failed, ""), worker.NotStartedReason},
	} {
		provider := managedProvider(t)
		err := provider.Intend(anIntent())
		err = errors.Join(err, provider.Received(onlyStart(t, provider), test.answer))
		start := onlyStart(t, provider)
		result, decided := start.Result()

		if err != nil || start.Waits() || !decided || result.Reason != test.reason {
			t.Errorf("%s: %v, %+v", name, err, start)
		}
	}
}

// Safety: without its receipt on the disk, a start stays unclaimed.
func TestReceivedFullDisk(t *testing.T) {
	t.Parallel()

	for _, step := range steps() {
		provider := managedProvider(t)

		err := provider.Intend(anIntent())
		if err != nil {
			t.Fatal(err)
		}

		provider.records = failingClaim(step)

		err = provider.Received(onlyStart(t, provider), aReceipt(time.Time{}))
		if got := onlyStart(t, provider); err == nil || !got.Unclaimed {
			t.Errorf("%s: %v, %+v", step, err, got)
		}
	}
}

// Safety: a receipt whose folder didn't sync once it was in place allows nothing.
func TestReceivedUnsyncedPlace(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)

	err := provider.Intend(anIntent())
	if err != nil {
		t.Fatal(err)
	}

	provider.records.Fail = func(at atomicfile.Step, path string) error {
		if at == atomicfile.SyncFolder && filepath.Base(path) == claimRecord {
			return errFull
		}

		return nil
	}

	err = provider.Received(onlyStart(t, provider), aReceipt(time.Time{}))
	if got := onlyStart(t, provider); err == nil || !got.Unclaimed {
		t.Errorf("%v, %+v", err, got)
	}
}

// failingClaim fails the given step of each write of the answer to a claim.
func failingClaim(step atomicfile.Step) atomicfile.Writer {
	var writer atomicfile.Writer

	writer.Fail = func(at atomicfile.Step, path string) error {
		// The record is written under a name of its own, and then placed.
		name, _, _ := strings.Cut(filepath.Base(path), ".")
		if at == step && name == claimRecord {
			return errFull
		}

		return nil
	}

	return writer
}

// A preparation gets the image by exactly the digest of the start, and leaves no
// folder of a workload. A digest that the registry doesn't have is its reason.
func TestPrepareStart(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	provider := standInProvider(t, reg, "exit 1")
	provider.Managed = true

	var needs worker.Preparation

	needs.Image, needs.ImageDigest = publishTools(t, reg)

	var heard atomic.Int64

	// What a worker that crashed has left doesn't stay.
	err := os.MkdirAll(filepath.Join(provider.State, partFolder+"crashed"), privateDir)

	err = errors.Join(
		err,
		provider.Prepare(t.Context(), needs, func(done int64) { heard.Add(1 + done) }),
	)
	found := provider.Starts(t.Context())
	parts, readErr := os.ReadDir(provider.State)

	if err != nil || readErr != nil || len(parts) != 0 || len(found.Unread) != 0 ||
		heard.Load() == 0 {
		t.Fatalf("prepared: %v, %v, left %v, heard %d", err, readErr, parts, heard.Load())
	}

	needs.ImageDigest = "sha256:" + strings.Repeat("0", 64)

	err = provider.Prepare(t.Context(), needs, func(int64) {})
	if err == nil || PreparationReason(err) == "" {
		t.Errorf("another digest: %v", err)
	}

	for failure, want := range map[error]string{
		errdef.ErrNotFound:      worker.ImageNotFound,
		workload.ErrUnsupported: worker.ImageInvalid,
		errFull:                 worker.PreparationFailed,
	} {
		if got := PreparationReason(failure); got != want {
			t.Errorf("%v: %s", failure, got)
		}
	}
}

// claimedStart has the folder of a claimed start that's due to boot.
func claimedStart(t *testing.T, deadline time.Time) (Provider, worker.Folder) {
	t.Helper()

	provider := managedProvider(t)
	err := errors.Join(provider.Intend(anIntent()))

	err = errors.Join(err, provider.Received(onlyStart(t, provider), aReceipt(deadline)))
	if err != nil {
		t.Fatal(err)
	}

	return provider, onlyStart(t, provider)
}

// launches counts the boots, and ends each one with failure.
type launches struct {
	count   int
	failure error
}

func (l *launches) launch(_ context.Context, _ worker.Folder, lock *files.Lock, _ due) error {
	l.count++

	return errors.Join(l.failure, lock.Unlock())
}

func free(context.Context) bool { return true }

// Safety: a start boots once, and only with its attempt on the disk.
func TestBootOnce(t *testing.T) {
	t.Parallel()

	provider, start := claimedStart(t, time.Time{})

	var boots launches

	err := errors.Join(provider.bootOnce(t.Context(), start, free, boots.launch),
		provider.bootOnce(t.Context(), start, free, boots.launch))
	got := onlyStart(t, provider)

	if err != nil || boots.count != 1 || got.Unbooted || !got.Claimed {
		t.Errorf("%d boots, %v, %+v", boots.count, err, got)
	}
}

// bootCheck is one thing that forbids a boot, and the reason that it stores.
type bootCheck struct {
	deadline time.Time
	change   func(*testing.T, Provider, worker.Folder)
	cause    string
}

func bootChecks() map[string]bootCheck {
	record := func(name string) func(*testing.T, Provider, worker.Folder) {
		return func(t *testing.T, _ Provider, start worker.Folder) {
			t.Helper()
			write(t, start.Dir, name, "{}")
		}
	}

	return map[string]bootCheck{
		"no receipt": {time.Time{}, func(t *testing.T, _ Provider, start worker.Folder) {
			t.Helper()
			remove(t, start.Dir, claimRecord)
		}, ""},
		"a held lock": {time.Time{}, func(t *testing.T, _ Provider, start worker.Folder) {
			t.Helper()
			hold(t, start.Dir)
		}, ""},
		"a marker":        {time.Time{}, record(markerRecord), ""},
		"an attempt":      {time.Time{}, record(attemptRecord), ""},
		"a stop":          {time.Time{}, stopBeforeBoot, worker.StoppedReason},
		"the deadline":    {time.Now().Add(-time.Second), nil, worker.DeadlineReason},
		"another machine": {time.Time{}, busyElsewhere, ""},
	}
}

func stopBeforeBoot(t *testing.T, provider Provider, start worker.Folder) {
	t.Helper()

	err := provider.Cause(start, worker.Cause{
		Reason: worker.StoppedReason, At: time.Now(), Grace: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Safety: each of the checks before a boot prevents it alone.
func TestBootChecks(t *testing.T) {
	t.Parallel()

	for name, test := range bootChecks() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, start := claimedStart(t, test.deadline)
			if test.change != nil {
				test.change(t, provider, start)
			}

			var boots launches

			err := provider.bootOnce(t.Context(), start, free, boots.launch)
			if boots.count != 0 || err != nil || storedCause(t, start.Dir) != test.cause {
				t.Fatalf("%d boots, %v, cause %q", boots.count, err, storedCause(t, start.Dir))
			}
		})
	}
}

// Safety: without room, nothing boots.
func TestBootWithoutRoom(t *testing.T) {
	t.Parallel()

	provider, start := claimedStart(t, time.Time{})

	var boots launches

	err := provider.bootOnce(t.Context(), start, func(context.Context) bool { return false },
		boots.launch)
	if err != nil || boots.count != 0 {
		t.Errorf("without room: %d boots, %v", boots.count, err)
	}
}

// busyElsewhere gives the folders another start whose machine may exist.
func busyElsewhere(t *testing.T, provider Provider, _ worker.Folder) {
	t.Helper()

	hold(t, managedFolder(t, provider, "another"))
}

func storedCause(t *testing.T, dir string) string {
	t.Helper()

	var record caused

	_, err := readRecord(dir, causeRecord, &record)
	if err != nil {
		t.Fatal(err)
	}

	return record.Reason
}

// Safety: a boot that fails before the marker ends the start, with its reason.
// One with a marker, and one that the worker's own end cuts off, don't.
func TestBootFailsBeforeMarker(t *testing.T) {
	t.Parallel()

	ended, cancel := context.WithCancel(t.Context())
	cancel()

	for name, test := range map[string]struct {
		failure  error
		marker   bool
		shutdown bool
		cause    string
	}{
		"a supervisor":  {errFull, false, false, worker.BootFailedReason},
		"an image":      {workload.ErrImage, false, false, worker.ImageReason},
		"after marker":  {errFull, true, false, ""},
		"shutting down": {context.Canceled, false, true, ""},
	} {
		provider, start := claimedStart(t, time.Time{})
		boots := launches{count: 0, failure: test.failure}
		launch := boots.launch

		if test.marker {
			launch = func(
				ctx context.Context, start worker.Folder, lock *files.Lock, ready due,
			) error {
				write(t, start.Dir, markerRecord, "{}")

				return boots.launch(ctx, start, lock, ready)
			}
		}

		ctx := t.Context()
		if test.shutdown {
			ctx = ended
		}

		err := provider.bootOnce(ctx, start, free, launch)
		cause := storedCause(t, start.Dir)

		if !errors.Is(err, test.failure) || cause != test.cause || boots.count != 1 {
			t.Errorf("%s: %v, cause %q", name, err, cause)
		}
	}
}

// Safety: over any order of crashes, failures, stops and a full disk, a start
// boots at most once.
func TestBootOrders(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		events := rapid.SliceOfN(rapid.SampledFrom(
			[]string{"boot it", "crashes", "fails", "stop it", "full", "space"},
		), 1, 8).Draw(run, "events")
		step := rapid.SampledFrom(steps()).Draw(run, "step")

		provider, start := claimedStart(t, time.Time{})
		ended, cancel := context.WithCancel(t.Context())
		cancel()

		var (
			boots  launches
			writer atomicfile.Writer
		)

		for _, event := range events {
			switch event {
			case "boot it":
				_ = provider.bootOnce(t.Context(), start, free, boots.launch)
			case "crashes": // The worker ends during the boot, and starts again.
				_ = provider.bootOnce(ended, start, free, boots.launch)
			case "fails":
				boots.failure = errFull
			case "stop it":
				_ = provider.Cause(start, worker.Cause{
					Reason: worker.StoppedReason, At: time.Now(), Grace: 0,
				})
			case "full":
				provider.records = failingDisk(attemptRecord, step).writer()
			case "space":
				provider.records = writer
			}
		}

		if boots.count > 1 {
			run.Fatalf("%d boots", boots.count)
		}
	})
}

// publishTools adds an image of a workload to reg, and returns its reference and
// its digest.
func publishTools(t *testing.T, reg *fixtureRegistry) (string, string) {
	t.Helper()

	layer := reg.Put("application/vnd.oci.image.layer.v1.tar", vmimagetest.Tar(t, nil))
	config := reg.Put("application/vnd.oci.image.config.v1+json", fmt.Appendf(nil,
		`{"os":"linux","architecture":%q,"rootfs":{"type":"layers","diff_ids":[%q]}}`,
		runtime.GOARCH, layer.Digest))
	image := reg.Manifest(t, config, layer)
	reg.Tag("custom/tools", latestTag, image)

	return reg.Host() + "/custom/tools:latest", image.Digest.String()
}

// Safety: the input is a private file of its start, which only a whole write
// leaves behind, and it goes on request.
func TestInputFile(t *testing.T) {
	t.Parallel()

	provider, start := claimedStart(t, time.Time{})

	for _, step := range steps() {
		provider.records = failingDisk(inputFile, step).writer()

		err := provider.Input(start, []byte("secret"))
		if err == nil || onlyStart(t, provider).HasInput {
			t.Fatalf("%s: %v", step, err)
		}
	}

	var writer atomicfile.Writer

	provider.records = writer
	err := provider.Input(start, []byte("secret"))
	info, statErr := os.Stat(filepath.Join(start.Dir, inputFile))

	if errors.Join(err, statErr) != nil || info == nil || info.Mode().Perm() != privateFile ||
		!onlyStart(t, provider).HasInput {
		t.Fatalf("stored: %v, %v", err, statErr)
	}

	checkDropInput(t, provider, start)
}

// checkDropInput wants the input gone on request, also a second time, and no
// write or delete for another reservation.
func checkDropInput(t *testing.T, provider Provider, start worker.Folder) {
	t.Helper()

	other := start
	other.Reservation++

	err := errors.Join(provider.DropInput(start), provider.DropInput(start))
	if err != nil || onlyStart(t, provider).HasInput ||
		!errors.Is(provider.DropInput(other), errOtherStart) ||
		!errors.Is(provider.Input(other, nil), errOtherStart) {
		t.Errorf("dropped: %v", err)
	}
}
