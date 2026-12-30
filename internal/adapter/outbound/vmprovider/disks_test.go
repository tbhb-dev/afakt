// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Damage a disk under its private names.

import (
	"bytes"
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

// failingClaim fails the given step of each write of the answer to a claim.
func failingClaim(step atomicfile.Step) atomicfile.Writer {
	var writer atomicfile.Writer

	writer.Fail = func(at atomicfile.Step, path string) error {
		if at == step && strings.HasPrefix(filepath.Base(path), claimRecord+".") {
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
	layer := reg.Put("application/vnd.oci.image.layer.v1.tar", vmimagetest.Tar(t, nil))
	config := reg.Put("application/vnd.oci.image.config.v1+json", fmt.Appendf(nil,
		`{"os":"linux","architecture":%q,"rootfs":{"type":"layers","diff_ids":[%q]}}`,
		runtime.GOARCH, layer.Digest))
	image := reg.Manifest(t, config, layer)
	reg.Tag("custom/tools", latestTag, image)

	var needs worker.Preparation

	needs.Image, needs.ImageDigest = reg.Host()+"/custom/tools:latest", image.Digest.String()

	var heard atomic.Int64

	err := provider.Prepare(t.Context(), needs, func(done int64) { heard.Add(1 + done) })
	found := provider.Starts(t.Context())
	left, readErr := os.ReadDir(provider.State)

	if err != nil || readErr != nil || len(left) != 0 || len(found.Unread) != 0 ||
		heard.Load() == 0 {
		t.Fatalf("prepared: %v, %v, left %v, heard %d", err, readErr, left, heard.Load())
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
