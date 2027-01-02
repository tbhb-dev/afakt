// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Damage disks and records under their private names.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"oras.land/oras-go/v2/errdef"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

const (
	anInstanceID = "workload_instance_01kc000000e008000000000001"
	profileOwner = "one"
	fixtureImage = "alpine@sha256:0000000000000000000000000000000000000000000000000000000000000000"
)

func anInstance() ManagedInstance {
	return ManagedInstance{Instance: anInstanceID, Reservation: 2, Attempt: 1}
}

func managedProvider(t *testing.T) Provider {
	t.Helper()

	var provider Provider

	provider.State, provider.Managed = t.TempDir(), true
	// Tests also run where there's no user manager.
	provider.leave = func(context.Context, *exec.Cmd, string) error { return nil }

	return provider
}

func write(t *testing.T, dir, name, data string) {
	t.Helper()

	err := os.WriteFile(filepath.Join(dir, name), []byte(data), privateFile)
	if err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, dir, name string) {
	t.Helper()

	err := os.Remove(filepath.Join(dir, name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func hold(t *testing.T, dir string) {
	t.Helper()

	path := filepath.Join(dir, ownerLock)

	err := atomicfile.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	lock, err := files.TryLock(path, files.Exclusive)
	if err != nil {
		t.Fatal(err)
	}

	released := false
	release := func() {
		if !released {
			released = true
			_ = lock.Unlock()
		}
	}

	t.Cleanup(release)
}

func managedFolder(t *testing.T, provider Provider, workloadID string) string {
	t.Helper()

	dir := provider.Folder(workloadID)

	err := os.MkdirAll(dir, privateDir)
	if err != nil {
		t.Fatal(err)
	}

	var plan boot

	plan.Managed = true
	plan.Spec.Labels = map[string]string{idLabel: workloadID}

	var writer atomicfile.Writer

	var record intent

	record.ManagedInstance, record.Workload = anInstance(), workloadID

	err = errors.Join(
		atomicfile.Create(filepath.Join(dir, ownerLock)),
		writeBoot(dir, plan),
		writeRecord(writer, dir, instanceRecord, record),
	)
	if err != nil {
		t.Fatal(err)
	}

	return dir
}

func onlyInstance(t *testing.T, provider Provider) workloads.Folder {
	t.Helper()

	found := provider.Instances(t.Context())
	if len(found.Unread) != 0 || len(found.Instances) != 1 {
		t.Fatalf("instances %+v, unread %v", found.Instances, found.Unread)
	}

	return found.Instances[0]
}

func steps() []atomicfile.Step {
	return []atomicfile.Step{
		atomicfile.Write, atomicfile.Sync, atomicfile.Rename, atomicfile.SyncFolder,
	}
}

func failingRecord(target string, step atomicfile.Step) atomicfile.Writer {
	var writer atomicfile.Writer

	writer.Fail = func(at atomicfile.Step, path string) error {
		name, _, _ := strings.Cut(filepath.Base(path), ".")
		if at == step && name == target {
			return errFull
		}

		return nil
	}

	return writer
}

func TestPrepareDisksTogether(t *testing.T) {
	needsUnix(t, "the disks' files aren't made as Windows needs them")

	t.Parallel()

	dir := t.TempDir()

	var group sync.WaitGroup

	failures := make([]error, 8)

	for i := range failures {
		group.Go(func() { failures[i] = PrepareDisks(dir) })
	}

	group.Wait()

	made := errors.Join(failures...)
	for _, name := range []string{"scratch", workspaceDisk, homeDiskFile} {
		info, err := os.Stat(filepath.Join(dir, name))
		if made != nil || err != nil || info == nil ||
			info.Size() != diskSize || info.Mode().Perm() != privateFile {
			t.Fatalf("%s: %v, %v", name, info, err)
		}
	}
}

func TestDamagedDiskRefused(t *testing.T) {
	t.Parallel()

	data := bytes.Repeat([]byte("x"), 4096)

	for _, target := range []string{workspaceDisk, homeDiskFile} {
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
			path := filepath.Join(dir, target)

			err := os.WriteFile(path, test.data, privateFile)
			if test.marked {
				err = errors.Join(err, os.WriteFile(path+newMark, nil, privateFile))
			}

			err = errors.Join(err, PrepareDisks(dir))
			if !errors.Is(err, errDamaged) {
				t.Fatalf("%s %s: %v", target, name, err)
			}

			after, err := os.ReadFile(filepath.Clean(path))
			if err != nil || !bytes.Equal(after, test.data) {
				t.Fatalf("%s %s changed: %v", target, name, err)
			}
		}
	}
}

func writeLate(t *testing.T, path string) {
	t.Helper()

	file, err := os.OpenFile(filepath.Clean(path), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}

	_, err = file.WriteAt([]byte("x"), diskSize-1<<19)

	err = errors.Join(err, file.Close())
	if err != nil {
		t.Fatal(err)
	}
}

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

func checkFormatsDisk(t *testing.T, plan boot, template, used string) {
	t.Helper()

	path := filepath.Join(plan.Templates, template)
	first, firstErr := plan.formatsDisk(template, path)
	written, writtenErr := plan.formatsDisk(template, used)
	_, missingErr := plan.formatsDisk(template, used+"-missing")

	removed := os.Remove(path + newMark)
	unmarked, unmarkedErr := plan.formatsDisk(template, path)

	err := errors.Join(firstErr, writtenErr, removed, unmarkedErr)
	if err != nil || !first || written || unmarked || !errors.Is(missingErr, os.ErrNotExist) {
		t.Fatalf("%s: err=%v first=%t written=%t unmarked=%t missing=%v",
			template, err, first, written, unmarked, missingErr)
	}
}

func TestFirstBootGate(t *testing.T) {
	t.Parallel()

	var plan boot

	plan.Templates = t.TempDir()
	used := filepath.Join(t.TempDir(), "used")

	err := errors.Join(
		PrepareDisks(plan.Templates),
		os.WriteFile(used, append(make([]byte, 3<<20), 'x'), privateFile),
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, template := range []string{workspaceDisk, homeDiskFile} {
		checkFormatsDisk(t, plan, template, used)
	}

	if firstBootScript(nil) != "" || firstBootScript([]string{workDisk}) != FirstBoot {
		t.Fatal("unexpected first boot script for none or work only")
	}

	for _, disks := range [][]string{{homeDisk}, {workDisk, homeDisk}} {
		got := firstBootScript(disks)
		if !strings.Contains(got, "mkfs.ext4 -qF -J size=64 ") ||
			!strings.Contains(got, "/guest disk home") {
			t.Fatalf("%v: %q", disks, got)
		}
	}
}

func TestCommandLinePrintable(t *testing.T) {
	needsUnix(t, "the first boot's script runs in a POSIX shell")

	t.Parallel()

	for _, disks := range [][]string{{workDisk}, {homeDisk}, {workDisk, homeDisk}} {
		_, script, _ := strings.Cut(firstBootScript(disks), ` sh -c "`)
		check := exec.CommandContext(t.Context(), "/bin/sh", "-n")
		check.Stdin = strings.NewReader(strings.TrimSuffix(script, `"`))

		out, err := check.CombinedOutput()
		if err != nil || script == "" {
			t.Fatalf("first boot script %v: %v, %s", disks, err, out)
		}
	}

	rapid.Check(t, func(draw *rapid.T) {
		size := rapid.Int64Range(diskSize, workloads.MaxDiskSize)
		scratch := size.Draw(draw, "scratch")
		work, home := size.Draw(draw, "work"), size.Draw(draw, "home")
		suffix := firstBootScript([]string{workDisk, homeDisk})
		line := fmt.Sprintf("panic=1 afakt.scratch=%d afakt.work=%d afakt.home=%d%s",
			scratch, work, home, suffix)

		if strings.ContainsFunc(line, func(r rune) bool { return r < ' ' || r > '~' }) {
			draw.Fatalf("kernel command line: %q", line)
		}
	})
}

func anIntent() workloads.Intent {
	var intent workloads.Intent

	intent.InstanceID, intent.Reservation = anInstanceID, anInstance().Reservation
	intent.WorkerID = "worker_01kc000000e008000000000001"
	intent.WorkloadID, intent.Image = profileOwner, fixtureImage
	_, intent.ImageDigest, _ = strings.Cut(fixtureImage, "@")
	intent.VCPUs, intent.Memory = 1, "1GiB"
	intent.WorkspaceBytes, intent.ScratchBytes = workloads.MinDiskSize, workloads.MinDiskSize

	return intent
}

func aReceipt(deadline time.Time) workloads.ClaimAnswer {
	var answer workloads.ClaimAnswer

	answer.Receipt.Control, answer.Receipt.Run = 1, 1
	answer.Receipt.ClaimedAt = time.Now().UTC().Round(0)
	answer.Receipt.Deadline = deadline
	answer.Receipt.Command = []string{"make"}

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
	instance := onlyInstance(t, provider)

	if err != nil || !instance.Unclaimed || instance.WorkloadID != profileOwner ||
		!instance.Listed() {
		t.Fatalf("intent: %v, %+v", err, instance)
	}

	checkIntendReplace(t, provider, first, later)
}

func checkIntendReplace(t *testing.T, provider Provider, first, later workloads.Intent) {
	t.Helper()

	err := provider.Intend(later)
	replaced := onlyInstance(t, provider)

	if err != nil || replaced.Reservation != later.Reservation {
		t.Fatalf("replaced: %v, %+v", err, replaced)
	}

	err = provider.Received(replaced, aReceipt(time.Time{}))
	if err != nil || !errors.Is(provider.Intend(first), errOtherInstance) {
		t.Fatalf("an intent over a receipt: %v", err)
	}

	got := onlyInstance(t, provider)
	if got.Reservation != later.Reservation || got.Unclaimed || !got.Unbooted || !got.Listed() {
		t.Errorf("after the receipt: %+v", got)
	}
}

// Safety: a folder holding a claimed instance stays in what Scan reports until it
// is ended and answered.
func TestClaimedInstanceStaysInScan(t *testing.T) {
	t.Parallel()

	provider, instance := claimedInstance(t, time.Time{})
	if !instance.Claimed || !instance.Listed() {
		t.Fatalf("claimed instance: %+v", instance)
	}

	err := provider.Cause(instance, workloads.Cause{
		Reason: workloads.StoppedReason, At: time.Now(), Grace: 0,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Ended (cause stored, machine gone) but not answered yet: still in Scan and Listed.
	afterCause := onlyInstance(t, provider)
	if afterCause.Cause == nil || !afterCause.Gone || !afterCause.Listed() {
		t.Fatalf("before answer: %+v", afterCause)
	}

	err = provider.Answered(afterCause, domain.EndedAnswer)
	if err != nil {
		t.Fatal(err)
	}

	afterAnswer := onlyInstance(t, provider)
	if afterAnswer.Answer != domain.EndedAnswer || afterAnswer.Listed() {
		t.Fatalf("after answer: %+v", afterAnswer)
	}
}

func TestReceivedKeepsLaunchFields(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	provider.Link = filepath.Join(t.TempDir(), "link.sock")
	deadline := time.Now().Add(time.Hour).UTC().Round(0)

	err := provider.Intend(anIntent())
	instance := onlyInstance(t, provider)
	answer := aReceipt(deadline)
	answer.Receipt.LLMProfile = "claude-code:primary"
	answer.Receipt.Stdin = true

	err = errors.Join(err, provider.Received(instance, answer), provider.Received(instance, answer))
	if err != nil {
		t.Fatal(err)
	}

	other := answer
	other.Receipt.Deadline = deadline.Add(time.Second)
	afterDeadline := provider.Received(instance, other)
	other = answer
	other.Receipt.LLMProfile = "claude-code:other"
	afterProfile := provider.Received(instance, other)
	other = answer
	other.Receipt.Command = []string{"false"}
	afterCommand := provider.Received(instance, other)
	other = answer
	other.Receipt.Stdin = false
	afterStdin := provider.Received(instance, other)

	for _, rejection := range []error{afterDeadline, afterProfile, afterCommand, afterStdin} {
		if !errors.Is(rejection, errOtherReceipt) {
			t.Errorf("the driver took changed launch fields: %v", rejection)
		}
	}

	ready, err := readDue(onlyInstance(t, provider))
	if err != nil || !ready.claim.Deadline.Equal(deadline) ||
		!slices.Equal(ready.claim.Command, answer.Receipt.Command) ||
		ready.claim.LLMProfile != answer.Receipt.LLMProfile {
		t.Fatalf("receipt after repeated claims: %+v, %v", ready.claim, err)
	}

	checkClaimPlan(t, provider, instance.Dir, ready, answer.Receipt)
}

func checkClaimPlan(
	t *testing.T,
	provider Provider,
	dir string,
	ready due,
	receipt workloads.Receipt,
) {
	t.Helper()

	spec, err := ready.spec()

	handle := new(guest)
	handle.dir = dir

	plan := provider.plan(handle, spec, ready.claim.LLMProfile)

	if err != nil || !slices.Equal(plan.Spec.Command, receipt.Command) || plan.Model == nil ||
		plan.Model.Profile != receipt.LLMProfile || plan.Model.Socket != provider.Link ||
		plan.Spec.Resources.Disks.Home != workloads.DefaultDiskSizes().Home {
		t.Errorf("boot command %q, disks %+v, model %+v, error %v",
			plan.Spec.Command, plan.Spec.Resources.Disks, plan.Model, err)
	}

	records := new(recorder)
	records.dir, records.boot.ManagedInstance = dir, ready.claim.ManagedInstance

	_, bootReceipt, err := records.claim()
	if err != nil || !bootReceipt.Stdin || bootReceipt.StdinContent != nil {
		t.Errorf("boot receipt after reading the record again: %+v, %v", bootReceipt, err)
	}
}

// A claim without a command runs the image's own, and one with a command runs
// that after the image's entrypoint.
func TestImageCommandOfClaim(t *testing.T) {
	t.Parallel()

	const entry = "/entry"

	var image imagedisk.Image

	image.Entrypoint, image.Cmd = []string{entry}, []string{"default"}

	for name, test := range map[string]struct{ claimed, want []string }{
		"none":    {[]string{}, []string{entry, "default"}},
		"its own": {[]string{"mine"}, []string{entry, "mine"}},
	} {
		var ready due

		ready.intent.Memory, ready.claim.Command = "1GiB", test.claimed

		spec, err := ready.spec()
		if err != nil {
			t.Fatal(err)
		}

		create, err := containerCreate(image, spec)
		if err != nil || create.Hold || !slices.Equal(create.Args, test.want) {
			t.Errorf("%s: %+v, %v", name, create, err)
		}
	}

	// An image without a command isn't held open in its place.
	var (
		ready due
		bare  imagedisk.Image
	)

	ready.intent.Memory = "2GiB"

	spec, err := ready.spec()
	if err != nil {
		t.Fatal(err)
	}

	_, err = containerCreate(bare, spec)
	if !errors.Is(err, errNoImageCommand) {
		t.Errorf("an image without a command: %v", err)
	}
}

func TestReceivedEnds(t *testing.T) {
	t.Parallel()

	stopped := aReceipt(time.Time{})
	stopped.Receipt.Stopped = true

	ended := func(outcome, reason string) workloads.ClaimAnswer {
		var answer workloads.ClaimAnswer

		answer.Ended = &workloads.Disposition{Outcome: outcome, Reason: reason}

		return answer
	}

	for name, test := range map[string]struct {
		answer workloads.ClaimAnswer
		reason string
	}{
		"a stop":        {stopped, workloads.StoppedReason},
		"stopped early": {ended(workloads.ResultStopped, ""), workloads.StoppedReason},
		"no worker":     {ended(workloads.ResultFailed, "no-worker-fits"), "no-worker-fits"},
		"without words": {ended(workloads.ResultFailed, ""), workloads.NotStartedReason},
	} {
		provider := managedProvider(t)
		err := provider.Intend(anIntent())
		err = errors.Join(err, provider.Received(onlyInstance(t, provider), test.answer))
		instance := onlyInstance(t, provider)

		if err != nil || instance.Cause == nil || instance.Cause.Reason != test.reason {
			t.Errorf("%s: %v, %+v", name, err, instance)
		}
	}
}

func TestReceivedFullDisk(t *testing.T) {
	t.Parallel()

	for _, step := range steps() {
		provider := managedProvider(t)

		err := provider.Intend(anIntent())
		if err != nil {
			t.Fatal(err)
		}

		provider.records = failingRecord(claimRecord, step)

		err = provider.Received(onlyInstance(t, provider), aReceipt(time.Time{}))
		if got := onlyInstance(t, provider); err == nil || !got.Unclaimed {
			t.Errorf("%s: %v, %+v", step, err, got)
		}
	}
}

func TestPreparationReason(t *testing.T) {
	t.Parallel()

	for failure, want := range map[error]string{
		errdef.ErrNotFound:       domain.ImageNotFound,
		workloads.ErrUnsupported: domain.ImageInvalid,
		errFull:                  domain.PreparationFailed,
	} {
		if got := PreparationReason(failure); got != want {
			t.Errorf("%v: %s", failure, got)
		}
	}
}

func claimedInstance(t *testing.T, deadline time.Time) (Provider, workloads.Folder) {
	t.Helper()

	provider := managedProvider(t)

	err := errors.Join(
		provider.Intend(anIntent()),
		provider.Received(onlyInstance(t, provider), aReceipt(deadline)),
	)
	if err != nil {
		t.Fatal(err)
	}

	return provider, onlyInstance(t, provider)
}

type launches struct {
	count   int
	failure error
}

func (l *launches) launch(_ context.Context, _ workloads.Folder, lock *files.Lock, _ due) error {
	l.count++
	_ = lock.Unlock()

	return l.failure
}

func free(context.Context) bool { return true }

func storedCause(t *testing.T, dir string) string {
	t.Helper()

	var record caused

	_, err := readRecord(dir, causeRecord, &record)
	if err != nil {
		t.Fatal(err)
	}

	return record.Reason
}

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
		"a supervisor":  {errFull, false, false, workloads.BootFailedReason},
		"an image":      {workloads.ErrImage, false, false, workloads.ImageReason},
		"after marker":  {errFull, true, false, ""},
		"shutting down": {context.Canceled, false, true, ""},
	} {
		provider, instance := claimedInstance(t, time.Time{})
		boots := launches{count: 0, failure: test.failure}
		launch := boots.launch

		if test.marker {
			launch = func(
				ctx context.Context, instance workloads.Folder, lock *files.Lock, ready due,
			) error {
				write(t, instance.Dir, markerRecord, "{}")

				return boots.launch(ctx, instance, lock, ready)
			}
		}

		ctx := t.Context()
		if test.shutdown {
			ctx = ended
		}

		err := provider.bootOnce(ctx, instance, 1, free, launch)
		cause := storedCause(t, instance.Dir)

		if !errors.Is(err, test.failure) || cause != test.cause || boots.count != 1 {
			t.Errorf("%s: %v, cause %q", name, err, cause)
		}
	}
}

func TestBootOnceRefuses(t *testing.T) {
	t.Parallel()

	t.Run("missing receipt", func(t *testing.T) {
		t.Parallel()

		provider := managedProvider(t)

		err := provider.Intend(anIntent())
		if err != nil {
			t.Fatal(err)
		}

		assertNoBoot(t, provider, onlyInstance(t, provider), free, nil, "")
	})

	t.Run("mismatched reservation", func(t *testing.T) {
		t.Parallel()

		provider, instance := claimedInstance(t, time.Time{})
		stale := instance
		stale.Reservation++
		assertNoBoot(t, provider, stale, free, errOtherInstance, "")

		mismatchClaimReservation(t, provider, instance)
		assertNoBoot(t, provider, instance, free, nil, "")
	})

	t.Run("expired deadline", func(t *testing.T) {
		t.Parallel()

		provider, instance := claimedInstance(t, time.Now().Add(-time.Second))
		assertNoBoot(t, provider, instance, free, nil, workloads.DeadlineReason)
	})

	t.Run("held lock", func(t *testing.T) {
		t.Parallel()

		provider, instance := claimedInstance(t, time.Time{})
		hold(t, instance.Dir)
		assertNoBoot(t, provider, instance, free, nil, "")
	})

	t.Run("no room", func(t *testing.T) {
		t.Parallel()

		provider, instance := claimedInstance(t, time.Time{})
		noRoom := func(context.Context) bool { return false }
		assertNoBoot(t, provider, instance, noRoom, nil, "")
	})
}

func assertNoBoot(
	t *testing.T,
	provider Provider,
	instance workloads.Folder,
	room func(context.Context) bool,
	wantErr error,
	wantCause string,
) {
	t.Helper()

	var boots launches

	err := provider.bootOnce(t.Context(), instance, 1, room, boots.launch)
	if boots.count != 0 {
		t.Fatalf("boots = %d, want 0", boots.count)
	}

	if wantErr == nil && err != nil || wantErr != nil && !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}

	if cause := storedCause(t, instance.Dir); cause != wantCause {
		t.Fatalf("cause = %q, want %q", cause, wantCause)
	}
}

func mismatchClaimReservation(t *testing.T, provider Provider, instance workloads.Folder) {
	t.Helper()

	var claim claimed

	_, err := readRecord(instance.Dir, claimRecord, &claim)
	if err != nil {
		t.Fatal(err)
	}

	claim.Reservation++

	err = writeRecord(provider.records, instance.Dir, claimRecord, claim)
	if err != nil {
		t.Fatal(err)
	}
}

// Safety: over any order of crashes, failures, stops and a full disk, an instance
// boots at most once.
func TestBootOrders(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		events := rapid.SliceOfN(rapid.SampledFrom(
			[]string{"boot it", "crashes", "fails", "stop it", "full", "space"},
		), 1, 8).Draw(run, "events")
		step := rapid.SampledFrom(steps()).Draw(run, "step")

		provider, instance := claimedInstance(t, time.Time{})
		ended, cancel := context.WithCancel(t.Context())
		cancel()

		var (
			boots  launches
			writer atomicfile.Writer
		)

		for _, event := range events {
			switch event {
			case "boot it":
				_ = provider.bootOnce(t.Context(), instance, 1, free, boots.launch)
			case "crashes":
				_ = provider.bootOnce(ended, instance, 1, free, boots.launch)
			case "fails":
				boots.failure = errFull
			case "stop it":
				_ = provider.Cause(instance, workloads.Cause{
					Reason: workloads.StoppedReason, At: time.Now(), Grace: 0,
				})
			case "full":
				provider.records = failingRecord(attemptRecord, step)
			case "space":
				provider.records = writer
			}
		}

		if boots.count > 1 {
			run.Fatalf("%d boots", boots.count)
		}
	})
}

func TestInputFile(t *testing.T) {
	needsUnix(t, "a file has no permission bits there")

	t.Parallel()

	provider, instance := claimedInstance(t, time.Time{})

	for _, step := range steps() {
		provider.records = failingRecord(inputFile, step)

		err := provider.Input(instance, []byte("secret"))
		if err == nil || onlyInstance(t, provider).HasInput {
			t.Fatalf("%s: %v", step, err)
		}
	}

	var writer atomicfile.Writer

	// What a worker that crashed before the rename has left.
	abandoned := partFolder + "abandoned"
	write(t, instance.Dir, abandoned, "sec")

	provider.records = writer
	err := provider.Input(instance, []byte("secret"))
	info, statErr := os.Stat(filepath.Join(instance.Dir, inputFile))

	if errors.Join(err, statErr) != nil || info == nil || info.Mode().Perm() != privateFile ||
		!onlyInstance(t, provider).HasInput {
		t.Fatalf("stored: %v, %v", err, statErr)
	}

	_, err = os.Lstat(filepath.Join(instance.Dir, abandoned))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the part of an input stayed: %v", err)
	}

	checkDropInput(t, provider, instance)
}

func checkDropInput(t *testing.T, provider Provider, instance workloads.Folder) {
	t.Helper()

	other := instance
	other.Reservation++

	err := errors.Join(provider.DropInput(instance), provider.DropInput(instance))
	if err != nil || onlyInstance(t, provider).HasInput ||
		!errors.Is(provider.DropInput(other), errOtherInstance) ||
		!errors.Is(provider.Input(other, nil), errOtherInstance) {
		t.Errorf("dropped: %v", err)
	}
}
