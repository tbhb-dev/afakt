// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

const (
	tryProfile   = "claude-code:try"
	namedWorker  = "alpha"
	startCommand = "true"
	stepHangup   = "hangup" // The terminal closes in the middle of a boot or a copy.
)

// starter is a computer that boots workloads, and notes the steps. One of them can fail.
type starter struct {
	computer

	fails    string
	err      error
	free     uint64
	instance Instance
	attached Attached
	guest    Guest  // What a launch returns.
	booting  func() // Called in the middle of the boot of a run, and of a copy.
	passing  func(step string)
}

func newStarter(fails string) *starter {
	var made starter

	made.fails, made.err, made.free = fails, errStep, domain.MinFreeSpace
	made.booting, made.passing = func() {}, func(string) {}

	return &made
}

//nolint:ireturn // As the interface says.
func (s *starter) Open(context.Context) (Boot, string, error) {
	return s, "/link.sock", s.pass("open")
}

func (s *starter) Check(_ context.Context, path string) error { return s.pass("check " + path) }

func (s *starter) Prepare(context.Context) (Disk, error) {
	return Disk{Folder: "/state", Template: "/assets/workspace.ext4"}, s.pass("prepare")
}

func (s *starter) Free(folder string) (uint64, error) { return s.free, s.pass("free " + folder) }

func (s *starter) Resolve(_ context.Context, image string) (string, error) {
	return "resolved " + image, s.pass("resolve")
}

//nolint:ireturn // As the interface says.
func (s *starter) Launch(_ context.Context, instance Instance) (Guest, error) {
	s.instance = instance

	return s.guest, s.pass("launch")
}

//nolint:ireturn // As the interface says.
func (s *starter) Run(_ context.Context, instance Instance) (Attached, error) {
	s.instance = instance
	s.booting()

	return s.attached, s.pass("run")
}

func (s *starter) Bundle(
	ctx context.Context, _, _ string,
) (workloads.BundleInfo, io.ReadCloser, error) {
	s.booting()

	err := errors.Join(s.pass("bundle"), ctx.Err())

	return testBundle(0), io.NopCloser(strings.NewReader("")), err
}

//nolint:ireturn // As the interface says.
func (s *starter) Raw(context.Context, io.Reader) (Console, error) { return nil, s.pass("raw") }

func (*starter) Interrupts() (<-chan workloads.Signal, func()) { return nil, func() {} }

func (s *starter) Hangup(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	launching, cancel := context.WithCancel(ctx)
	if s.fails == stepHangup {
		s.booting = cancel
	}

	return launching, cancel, true
}

func (s *starter) service() Service {
	return Service{
		Host: s, ModelSocket: s, DiskSpace: s, Signals: s, Terminal: s, Repository: s,
		Faults: faultNames{}, Unavailable: nil,
	}
}

func (s *starter) pass(step string) error {
	s.steps = append(s.steps, step)
	s.passing(step)

	if step == s.fails {
		return s.err
	}

	return nil
}

// Safety: a start goes through its steps in order, and the first that fails is the last.
// Then there's no ID. The socket for models only matters with a profile, and the
// repository gets read right before the boot.
func TestCreateSteps(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var opts workloads.LocalOptions

		steps := []string{"open", "prepare", "free /state", "resolve", "launch"}

		if rapid.Bool().Draw(run, "profile") {
			opts.LLMProfile = tryProfile
			steps = slices.Insert(steps, 1, "check /link.sock")
		}

		fails := append([]string{""}, steps...)

		if rapid.Bool().Draw(run, "repository") {
			opts.Repository = repoFolder
			steps = slices.Insert(steps, len(steps)-1, "bundle")
			fails = steps // Without a guest, a copy can't succeed.
		}

		host := newStarter(rapid.SampledFrom(fails).Draw(run, "fails"))

		workloadID, err := host.service().Create(run.Context(), opts, nil, io.Discard)

		if last := slices.Index(steps, host.fails); last >= 0 {
			steps = steps[:last+1]
		}

		if !slices.Equal(host.steps, steps) {
			run.Errorf("went through %q, want %q", host.steps, steps)
		}

		if failed := host.fails != ""; errors.Is(err, errStep) != failed ||
			(workloadID == "") != failed {
			run.Errorf("failing at %q gives %q, %v", host.fails, workloadID, err)
		}

		// Without a number, nobody knows whether the disk has space.
		if errors.Is(err, errDiskFull) || errors.Is(err, errMainEnded) {
			run.Errorf("failing at %q names a fault: %v", host.fails, err)
		}
	})
}

// A command that can't get to the guest, or a full disk, ends each kind of start before
// anything runs or gets read.
func TestNothingStarted(t *testing.T) {
	t.Parallel()

	for _, full := range []bool{false, true} {
		host, command, want := newStarter(""), []string{"\xff"}, []string(nil)
		if full {
			host.free, command, want = 0, nil, []string{"open", "prepare", "free /state"}
		}

		var (
			opts   workloads.LocalOptions
			run    workloads.LocalRun
			stderr bytes.Buffer
		)

		check := func(what, workloadID string, err error) {
			t.Helper()

			if workloadID != "" || errors.Is(err, os.ErrInvalid) == full ||
				errors.Is(err, errDiskFull) != full {
				t.Errorf("%s: %q, %v", what, workloadID, err)
			}

			if !slices.Equal(host.steps, want) || stderr.Len() != 0 {
				t.Errorf("%s went through %q and said %q", what, host.steps, &stderr)
			}

			host.steps = nil
		}

		workloadID, err := host.service().Create(t.Context(), opts, command, &stderr)
		check("create", workloadID, err)

		run.Command = command
		_, err = host.service().Run(t.Context(), run, nil, &stderr, &stderr)
		check("run", "", err)

		_, code, err := host.service().
			RunMain(t.Context(), opts, nil, nil, command, nil, &stderr, &stderr)
		if code != UnknownStatus || !errors.Is(err, workloads.ErrNotStarted) {
			t.Errorf("the worker's run: %d, %v", code, err)
		}

		check("the worker's run", "", err)

		opts.Repository = repoFolder
		workloadID, err = host.service().Create(t.Context(), opts, command, &stderr)
		check("create with a repository", workloadID, err)
	}
}

// instanceOf returns what the options of the tests below have to become.
func instanceOf(workloadID string) Instance {
	var want Instance

	want.Profile, want.Spec.ImageRef = tryProfile, "resolved alpine"
	want.Spec.Command, want.Spec.Resources.Disks = []string{startCommand}, startOptions().Disks
	want.Spec.Labels = map[string]string{workloadLabel: workloadID}

	return want
}

func startOptions() workloads.LocalOptions {
	var opts workloads.LocalOptions

	opts.Image, opts.LLMProfile, opts.Worker = "alpine", tryProfile, namedWorker
	opts.Disks = workloads.DiskSizes{Workspace: 64 << 30, Scratch: 32 << 30}

	return opts
}

// An instance gets what its options say. The addresses are a copy.
func TestStart(t *testing.T) {
	t.Parallel()

	target := netip.MustParseAddrPort("10.0.0.5:5432")

	for _, allowed := range [][]netip.AddrPort{nil, {target}} {
		host, opts := newStarter(""), startOptions()
		opts.AllowPrivate = slices.Clone(allowed)

		workloadID, err := host.service().
			Create(t.Context(), opts, []string{startCommand}, io.Discard)

		clear(opts.AllowPrivate)

		want := instanceOf(workloadID)
		want.Spec.AllowPrivate = allowed

		if err != nil || workloadID == "" || !reflect.DeepEqual(host.instance, want) {
			t.Errorf("%q started %+v, want %+v: %v", workloadID, host.instance, want, err)
		}
	}
}

// The ID of a run is out before the boot, unless the workload goes with the command.
func TestRunStart(t *testing.T) {
	t.Parallel()

	for _, remove := range []bool{false, true} {
		var (
			opts   workloads.LocalRun
			stderr bytes.Buffer
		)

		opts.Options, opts.Command, opts.Remove = startOptions(), []string{startCommand}, remove
		opts.Streams.Terminal = "xterm"
		host := newStarter("run")

		_, err := host.service().Run(t.Context(), opts, nil, io.Discard, &stderr)
		workloadID := host.instance.Spec.Labels[workloadLabel]
		want, said := instanceOf(workloadID), workloadID+"\n"
		want.Spec.Streams, want.Remove = opts.Streams, remove

		if remove {
			said = ""
		}

		if !errors.Is(err, errStep) || !reflect.DeepEqual(host.instance, want) ||
			stderr.String() != said {
			t.Errorf("started %+v, want %+v, and said %q: %v", host.instance, want, &stderr, err)
		}
	}
}

// Only a worker's run always has an input, removes its workload, and has the worker's name.
// With a bundle, it also has the command that checks it out.
func TestRunMainStart(t *testing.T) {
	t.Parallel()

	command := []string{startCommand}
	bundle := sized(3)

	checkout, _, err := runInRepository(workspaceDir, *bundle, allThree(), command, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		bundle *workloads.BundleInfo
		args   []string
	}{{nil, command}, {bundle, checkout}} {
		host := newStarter("run")

		workloadID, _, err := host.service().
			RunMain(t.Context(), startOptions(), test.bundle, allThree(), command, nil, io.Discard, io.Discard)
		want := instanceOf(workloadID)
		want.Spec.Streams.Input, want.Remove, want.Worker = true, true, namedWorker
		want.Spec.Command = test.args

		if !errors.Is(err, errStep) || !errors.Is(err, workloads.ErrNotStarted) ||
			workloadID == "" ||
			!reflect.DeepEqual(host.instance, want) {
			t.Errorf("%q started %+v, want %+v: %v", workloadID, host.instance, want, err)
		}
	}
}

// After the boot, a worker's run has the status of the main process, and the error of a
// removal that failed. A repository that wasn't checked out has no status of the command.
func TestRunMainEnd(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		bundle  *workloads.BundleInfo
		removal error
		code    int
		want    error
	}{
		{nil, nil, domain.KilledStatus, nil},
		{nil, errRepoLocked, domain.KilledStatus, errRepoLocked},
		{sized(3), nil, UnknownStatus, workloads.ErrNotCheckedOut},
		{sized(3), errRepoLocked, UnknownStatus, workloads.ErrNotCheckedOut},
	} {
		host, attached := newStarter(""), newStubborn(test.removal)
		host.attached = attached

		close(attached.killed)

		_, code, err := host.service().
			RunMain(t.Context(), startOptions(), test.bundle, allThree(), nil, nil, io.Discard, io.Discard)
		if code != test.code || !errors.Is(err, test.want) ||
			test.removal != nil && !errors.Is(err, test.removal) ||
			errors.Is(err, workloads.ErrNotStarted) {
			t.Errorf("the worker's run: %d, %v, want %d, %v", code, err, test.code, test.want)
		}
	}
}

// Safety: a bundle with another size than its own starts nothing. Its last bytes would
// come from the input of the command, or go there.
func TestRunMainBundleSize(t *testing.T) {
	t.Parallel()

	for size, data := range map[int64]io.ReadSeeker{0: nil, 2: allThree(), 4: allThree()} {
		host := newStarter("")

		_, code, err := host.service().RunMain(t.Context(), startOptions(), sized(size),
			data, nil, strings.NewReader("l"), io.Discard, io.Discard)
		if code != UnknownStatus || !errors.Is(err, workloads.ErrNotStarted) ||
			len(host.steps) != 0 {
			t.Errorf("%d bytes: %d, %v after %q", size, code, err, host.steps)
		}
	}
}

// allThree are the bytes of each bundle in these tests.
func allThree() io.ReadSeeker { return strings.NewReader("all") }

// sized is a bundle that claims a size.
func sized(size int64) *workloads.BundleInfo {
	info := new(workloads.BundleInfo)
	info.Size = size

	return info
}

// If nobody can read the ID, nothing boots.
func TestRunWithoutID(t *testing.T) {
	t.Parallel()

	var opts workloads.LocalRun

	host := newStarter("")

	_, err := host.service().Run(t.Context(), opts, nil, io.Discard, failingWriter{})
	if !errors.Is(err, errRepoStep) || slices.Contains(host.steps, "run") {
		t.Errorf("went through %q: %v", host.steps, err)
	}
}

// A signal in the middle of a boot removes the workload, if that got so far. In raw
// mode, the terminal would send no signal.
func TestRunInterruptedBoot(t *testing.T) {
	t.Parallel()

	for removals := range 2 {
		var opts workloads.LocalRun

		host, attached := newStarter(stepHangup), newStubborn(errRepoLocked)
		if removals > 0 {
			host.attached = attached
		}

		opts.Streams.Terminal = "xterm"

		_, err := host.service().Run(t.Context(), opts, os.Stdin, io.Discard, io.Discard)
		if slices.Contains(host.steps, "raw") {
			t.Errorf("the boot had the terminal in raw mode: %q", host.steps)
		}

		if !errors.Is(err, ErrInterrupted) || attached.removed != removals ||
			errors.Is(err, errRepoLocked) != (removals > 0) {
			t.Errorf("%d removals, want %d: %v", attached.removed, removals, err)
		}
	}
}

// Liveness: Ctrl-C gets to a main process that runs, and a second one ends the wait.
// Without them, the run waits forever, and the bubble fails.
func TestRunPassesSignals(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var run workloads.LocalRun

		host, proc := newStarter(""), newStubborn(nil)
		defer close(proc.killed)

		host.attached = proc
		service := host.service()
		service.Signals = pressed{Host: nil, Signals: host, guest: nil}

		_, err := service.Run(t.Context(), run, nil, io.Discard, io.Discard)
		if got := <-proc.sent; !errors.Is(err, context.Canceled) || got != workloads.Interrupt {
			t.Errorf("the main process got %v: %v", got, err)
		}
	})
}

// If the terminal closes while a repository gets copied, nothing boots.
func TestRepositoryHangup(t *testing.T) {
	t.Parallel()

	var opts workloads.LocalOptions

	opts.Repository = repoFolder
	host := newStarter(stepHangup)

	_, err := host.service().Create(t.Context(), opts, nil, io.Discard)
	if !errors.Is(err, context.Canceled) || slices.Contains(host.steps, "launch") {
		t.Errorf("went through %q: %v", host.steps, err)
	}
}

// The error of a failed start that left files has the command that deletes them, and
// the disk that may be the cause.
func TestCreateReportsFilesLeft(t *testing.T) {
	t.Parallel()

	var opts workloads.LocalOptions

	host := newStarter("launch")
	host.err = errors.Join(workloads.ErrStopped, workloads.ErrFilesLeft)

	_, err := host.service().Create(t.Context(), opts, nil, io.Discard)
	remedy := "'afakt workload delete --local " + host.instance.Spec.Labels[workloadLabel] + "'"

	if said := fmt.Sprint(err); !errors.Is(err, workloads.ErrStopped) ||
		!strings.Contains(said, "or check /assets/workspace.ext4: ") ||
		!strings.Contains(said, remedy) {
		t.Fatalf("create: %v", err)
	}
}
