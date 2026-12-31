// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

type launchFunc func(context.Context, workloads.Folder, *files.Lock, due) error

// endsAt is a launch whose supervisor is gone again with result.
func endsAt(result error) launchFunc {
	return func(_ context.Context, _ workloads.Folder, lock *files.Lock, _ due) error {
		return errors.Join(lock.Unlock(), result)
	}
}

// records opens the recorder of a boot, after the boot record that each real
// launch writes.
func records(instance workloads.Folder) (*recorder, error) {
	var plan boot

	plan.Managed = true
	plan.Spec.Labels = map[string]string{idLabel: instance.WorkloadID}

	err := writeBoot(instance.Dir, plan)
	if err != nil {
		return nil, err
	}

	return openRecorder(instance.Dir)
}

// marks is a launch whose supervisor writes the marker and is gone again,
// without a start time.
func marks(t *testing.T, result error) launchFunc {
	t.Helper()

	return func(_ context.Context, instance workloads.Folder, lock *files.Lock, _ due) error {
		rec, err := records(instance)
		if err == nil {
			err = rec.mark()
		}

		if err != nil {
			t.Error(err)
		}

		return errors.Join(lock.Unlock(), result)
	}
}

// runsCommand is a launch whose supervisor sees the command end with status 0.
func runsCommand(t *testing.T) launchFunc {
	t.Helper()

	return func(_ context.Context, instance workloads.Folder, lock *files.Lock, _ due) error {
		rec, err := records(instance)
		if err == nil {
			cfg := watched(rec)
			err = cfg.Created()
			cfg.Ran()
			cfg.Exited(0)

			err = errors.Join(err, rec.recordExit(0))
		}

		if err != nil {
			t.Error(err)
		}

		return errors.Join(lock.Unlock())
	}
}

// startedAgain is the provider of a worker that has started again.
func startedAgain(provider Provider) Provider {
	var again Provider

	again.State, again.Managed = provider.State, true

	return again
}

func latestBoot(t *testing.T, dir string) attempted {
	t.Helper()

	latest, found, err := readAttempted(dir, anInstance())
	if err != nil || !found {
		t.Fatalf("latest boot: found %t, %v", found, err)
	}

	return latest
}

// wantBetweenBoots checks what an instance says while its next boot is due: it
// still starts, has no outcome and keeps the worker's room.
func wantBetweenBoots(t *testing.T, instance workloads.Folder) {
	t.Helper()

	result, decided := instance.Result()
	if decided || instance.Held || !instance.Unbooted || !instance.TakesRoom() ||
		!instance.Listed() || instance.Entry().Phase != workloads.PhaseStarting {
		t.Fatalf("between two boots: %+v, result %+v", instance, result)
	}
}

func wantEnded(t *testing.T, instance workloads.Folder, reason string) {
	t.Helper()

	result, decided := instance.Result()
	if !decided || result.Reason != reason || result.ExitCode != nil || instance.Waits() {
		t.Fatalf("ended: %t, %+v, want %q of %+v", decided, result, reason, instance)
	}
}

func TestBootRetryWorks(t *testing.T) {
	t.Parallel()

	for _, good := range []int{2, maxBoots} {
		provider, instance := claimedInstance(t, time.Time{})
		identities := bootUntil(t, provider, instance, good)
		got := onlyInstance(t, provider)
		result, decided := got.Result()

		if len(identities) != good || latestBoot(t, got.Dir).Number != good || got.Cause != nil ||
			!decided || result.Reason != "" || result.ExitCode == nil {
			t.Errorf("boot %d works: identities %v, %+v, result %+v", good, identities, got, result)
		}
	}
}

// bootUntil calls for more boots than there can be, of which the one with the
// number good works. It returns the identity of each boot.
func bootUntil(t *testing.T, provider Provider, instance workloads.Folder, good int) []string {
	t.Helper()

	var identities []string

	launch := func(
		ctx context.Context, instance workloads.Folder, lock *files.Lock, ready due,
	) error {
		identity := latestBoot(t, instance.Dir).Boot
		if slices.Contains(identities, identity) {
			t.Errorf("boot identity %s again", identity)
		}

		identities = append(identities, identity)

		boot := endsAt(errFull)
		if len(identities) == good {
			boot = runsCommand(t)
		}

		return boot(ctx, instance, lock, ready)
	}

	for range maxBoots + 2 {
		_ = provider.bootOnce(t.Context(), instance, 1, free, launch)
	}

	return identities
}

type failedBoots struct {
	boots    [maxBoots]launchFunc
	shutdown bool
	reason   string
}

func TestBootRetryStopsAtThree(t *testing.T) {
	t.Parallel()

	var (
		// An early failure is one that the launch returns. A late one comes
		// after the supervisor's first answer, so the launch has worked.
		early = endsAt(errFull)
		image = endsAt(workloads.ErrImage)
		late  = endsAt(nil)
	)

	for name, test := range map[string]failedBoots{
		"early": {[maxBoots]launchFunc{early, early, early}, false, workloads.BootFailedReason},
		"late":  {[maxBoots]launchFunc{late, late, late}, false, workloads.BootFailedReason},
		"an image at last": {
			[maxBoots]launchFunc{early, late, image}, false, workloads.ImageReason,
		},
		"an image before": {
			[maxBoots]launchFunc{image, image, late}, false, workloads.BootFailedReason,
		},
		"the worker stops each time": {
			[maxBoots]launchFunc{early, early, early}, true, workloads.BootFailedReason,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, instance := claimedInstance(t, time.Time{})
			failEachBoot(t, provider, instance, test)
			assertNoBoot(
				t,
				startedAgain(provider),
				instance,
				free,
				nil,
				storedCause(t, instance.Dir),
			)
			wantEnded(t, onlyInstance(t, provider), test.reason)
		})
	}
}

// failEachBoot boots the instance three times. Each boot is by a worker that has
// started again, which knows only what's on the disk.
func failEachBoot(t *testing.T, provider Provider, instance workloads.Folder, test failedBoots) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	if test.shutdown {
		cancel()
	}

	for number, launch := range test.boots {
		run := int64(number) + 1
		_ = startedAgain(provider).bootOnce(ctx, instance, run, free, launch)

		if got := latestBoot(t, instance.Dir); got.Number != number+1 || got.Run != run {
			t.Fatalf("boot %d by run %d is recorded as %+v", number+1, run, got)
		}

		if number+1 == maxBoots {
			return
		}

		wantBetweenBoots(t, onlyInstance(t, provider))

		if cause := storedCause(t, instance.Dir); cause != "" {
			t.Fatalf("cause %q after boot %d", cause, number+1)
		}
	}
}

// A failed boot leaves its files. The next one comes only once the virtual
// machine is proven gone, and makes the disks new.
func TestBootRetryWaitsForTheMachine(t *testing.T) {
	t.Parallel()

	provider, instance := claimedInstance(t, time.Time{})
	_ = provider.bootOnce(t.Context(), instance, 1, free, endsAt(nil))

	left := []string{scratchDisk, workspaceDisk, imageFile, vmImageFile}
	for _, name := range append(left, inputFile) {
		write(t, instance.Dir, name, "used")
	}

	err := errors.Join(
		os.Mkdir(filepath.Join(instance.Dir, bootDir), privateDir),
		// This process stands for a supervisor that still runs.
		recordProcess(instance.Dir, os.Getpid()),
	)
	if err != nil {
		t.Fatal(err)
	}

	assertNoBoot(t, provider, instance, free, nil, "")

	got := onlyInstance(t, provider)
	if got.Gone {
		t.Fatalf("gone while its process runs: %+v", got)
	}

	wantBetweenBoots(t, got)
	remove(t, instance.Dir, processRecord)

	booted := false

	err = provider.bootOnce(t.Context(), instance, 1, free,
		func(_ context.Context, instance workloads.Folder, lock *files.Lock, _ due) error {
			booted = true

			for _, name := range append(left, bootDir) {
				_, err := os.Lstat(filepath.Join(instance.Dir, name))
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("%s of the failed boot is there: %v", name, err)
				}
			}

			_, err := os.Lstat(filepath.Join(instance.Dir, inputFile))

			return errors.Join(err, lock.Unlock())
		})
	if err != nil || !booted {
		t.Fatalf("booted %t: %v", booted, err)
	}
}

func TestBootRetryEndsAtALimit(t *testing.T) {
	t.Parallel()

	t.Run("a stop", func(t *testing.T) {
		t.Parallel()

		provider, instance := claimedInstance(t, time.Time{})
		_ = provider.bootOnce(t.Context(), instance, 1, free, endsAt(errFull))

		err := provider.Cause(instance, workloads.Cause{
			Reason: workloads.StoppedReason, At: time.Now(), Grace: 0,
		})
		if err != nil {
			t.Fatal(err)
		}

		assertNoBoot(t, provider, instance, free, nil, workloads.StoppedReason)
		wantEnded(t, onlyInstance(t, provider), workloads.StoppedReason)
	})

	for name, test := range map[string]struct {
		limit  func(*claimed, time.Time)
		reason string
	}{
		"the deadline": {
			func(c *claimed, at time.Time) { c.Deadline = at }, workloads.DeadlineReason,
		},
		"the time to live": {
			func(c *claimed, at time.Time) { c.ExpiresAt = at }, workloads.ExpiredReason,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, instance := claimedInstance(t, time.Time{})
			_ = provider.bootOnce(t.Context(), instance, 1, free, endsAt(errFull))

			var claim claimed

			_, err := readRecord(instance.Dir, claimRecord, &claim)
			test.limit(&claim, time.Now().Add(-time.Second))

			err = errors.Join(err, writeRecord(provider.records, instance.Dir, claimRecord, claim))
			if err != nil {
				t.Fatal(err)
			}

			assertNoBoot(t, provider, instance, free, nil, test.reason)
			wantEnded(t, onlyInstance(t, provider), test.reason)
		})
	}
}

func TestBootRetryNotAfterTheMarker(t *testing.T) {
	t.Parallel()

	stopped, cancel := context.WithCancel(t.Context())
	cancel()

	for name, test := range map[string]struct {
		shutdown bool
		result   error
	}{
		"an early failure": {false, errFull},
		"a late failure":   {false, nil},
		"the worker stops": {true, context.Canceled},
	} {
		provider, instance := claimedInstance(t, time.Time{})

		ctx := t.Context()
		if test.shutdown {
			ctx = stopped
		}

		_ = provider.bootOnce(ctx, instance, 1, free, marks(t, test.result))
		again := startedAgain(provider)

		assertNoBoot(t, again, instance, free, nil, "")

		got := onlyInstance(t, again)
		if !got.Marker || !got.StartedAt.IsZero() || latestBoot(t, got.Dir).Number != 1 {
			t.Errorf("%s: %+v", name, got)
		}

		wantEnded(t, got, workloads.LostReason)
	}
}

func TestBootRetryDamagedCount(t *testing.T) {
	t.Parallel()

	const instanceFields = `{"instance":"` + anInstanceID + `","reservation":2,"attempt":1,`

	for name, record := range map[string]string{
		"no number":       instanceFields + `"boot":"a"}`,
		"too high":        instanceFields + `"boot":"a","number":4}`,
		"no identity":     instanceFields + `"number":1}`,
		"another's":       `{"instance":"other","reservation":2,"attempt":1,"boot":"a","number":1}`,
		"not a record":    "?",
		"an unknown part": instanceFields + `"boot":"a","number":1,"more":1}`,
	} {
		provider, instance := claimedInstance(t, time.Time{})
		write(t, instance.Dir, attemptRecord, record)

		var boots launches

		err := provider.bootOnce(t.Context(), instance, 1, free, boots.launch)
		found := provider.Instances(t.Context())

		if err == nil || boots.count != 0 || len(found.Unread) != 1 {
			t.Errorf("%s: %d boots, %v, unread %v", name, boots.count, err, found.Unread)
		}
	}
}

// A boot that began halfway through a look would read as one that failed, so
// none can. The look stops at a record that's a pipe, until the test writes it.
func TestNoBootBeginsDuringALook(t *testing.T) {
	t.Parallel()
	requireUnixFixture(t)

	provider, instance := claimedInstance(t, time.Time{})
	pipe := filepath.Join(instance.Dir, answerRecord)

	mkfifo := exec.CommandContext(t.Context(), "/usr/bin/mkfifo", answerRecord)
	mkfifo.Dir = instance.Dir

	err := mkfifo.Run()
	if err != nil {
		t.Fatal(err)
	}

	looked := make(chan workloads.Folders)

	go func() { looked <- provider.Instances(t.Context()) }()

	// The open returns once the look reads the pipe.
	writer, err := os.OpenFile(filepath.Clean(pipe), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}

	lock, lockErr := files.TryLock(filepath.Join(instance.Dir, ownerLock), files.Exclusive)
	if lock != nil {
		_ = lock.Unlock()
	}

	_, err = writer.WriteString(`{"instance":"` + anInstanceID +
		`","reservation":2,"attempt":1,"answer":"ended"}`)
	err = errors.Join(err, writer.Close())
	found := <-looked

	if !errors.Is(lockErr, files.ErrLocked) {
		t.Errorf("a boot could begin during the look: %v", lockErr)
	}

	if err != nil || len(found.Instances) != 1 {
		t.Errorf("%v: instances %+v, unread %v", err, found.Instances, found.Unread)
	}
}

// Safety: over any order of crashes, failures, stops, restarts and a full disk,
// an instance boots at most three times, and never once it has its marker.
func TestBootRetryOrders(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		events := rapid.SliceOfN(rapid.SampledFrom([]string{
			bootEvent,
			bootEvent,
			"crashes",
			"fails",
			"marks",
			"stop it",
			"restart",
			"full",
			"space",
		}), 1, 12).Draw(run, "events")
		step := rapid.SampledFrom(steps()).Draw(run, "step")

		var model bootModel

		model.t = t
		model.provider, model.instance = claimedInstance(t, time.Time{})

		for _, event := range events {
			model.apply(event, step)
		}

		if model.boots > maxBoots || model.afterMarker {
			run.Fatalf("%d boots, one after the marker: %t", model.boots, model.afterMarker)
		}
	})
}

// bootEvent is a call for a boot.
const bootEvent = "boot it"

type bootModel struct {
	t                            *testing.T
	provider                     Provider
	instance                     workloads.Folder
	boots                        int
	failure                      error
	mark, hasMarker, afterMarker bool
}

func (m *bootModel) launch(
	ctx context.Context, instance workloads.Folder, lock *files.Lock, ready due,
) error {
	m.boots++
	m.afterMarker = m.afterMarker || m.hasMarker

	if m.mark {
		m.hasMarker = true

		return marks(m.t, m.failure)(ctx, instance, lock, ready)
	}

	return endsAt(m.failure)(ctx, instance, lock, ready)
}

func (m *bootModel) apply(event string, step atomicfile.Step) {
	switch event {
	case bootEvent:
		_ = m.provider.bootOnce(m.t.Context(), m.instance, 1, free, m.launch)
	case "crashes":
		ended, cancel := context.WithCancel(m.t.Context())
		cancel()

		_ = m.provider.bootOnce(ended, m.instance, 1, free, m.launch)
	case "fails":
		m.failure = errFull
	case "marks":
		m.mark = true
	case "stop it":
		_ = m.provider.Cause(m.instance, workloads.Cause{
			Reason: workloads.StoppedReason, At: time.Now(), Grace: 0,
		})
	case "restart":
		m.provider = startedAgain(m.provider)
	case "full":
		m.provider.records = failingRecord(attemptRecord, step)
	case "space":
		m.provider.records = atomicfile.Writer{Fail: nil}
	}
}
