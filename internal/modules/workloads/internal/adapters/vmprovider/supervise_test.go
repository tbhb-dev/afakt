// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Exercise private supervision and stream helpers.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	guestapi "go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/controlwire"
)

var (
	errGone = errors.New("the guest is gone")
	errFull = errors.New("the disk is full")
)

type standIn struct {
	control.Backend

	ended chan struct{}
	save  func(context.Context) error
	why   error // Nil means [errGone].
}

func (s standIn) Ended() <-chan struct{} { return s.ended }

func (s standIn) Err() error {
	if s.why != nil {
		return s.why
	}

	return errGone
}

func (s standIn) Save(ctx context.Context) error {
	return s.save(ctx)
}

func (standIn) Watch(ctx context.Context, _ time.Duration, _ io.Writer) { <-ctx.Done() }
func (standIn) MainOutputDone() <-chan struct{}                         { return nil }
func (standIn) Close()                                                  {}

func guestThat(save func(context.Context) error) standIn {
	return standIn{Backend: nil, ended: make(chan struct{}), save: save, why: nil}
}

func saves(context.Context) error { return nil }
func fails(context.Context) error { return errFull }
func hangs(ctx context.Context) error {
	<-ctx.Done()

	return errors.Join(ctx.Err())
}

type endingVM struct {
	exited    chan workloads.VMExit
	destroyed atomic.Bool
}

func newEndingVM() *endingVM {
	machine := new(endingVM)
	machine.exited = make(chan workloads.VMExit, 1)

	return machine
}

func (v *endingVM) Guest() net.Listener             { return nil }
func (v *endingVM) Exited() <-chan workloads.VMExit { return v.exited }
func (v *endingVM) Destroy(context.Context) error {
	v.destroyed.Store(true)

	return nil
}

type superviseCase struct {
	save  func(context.Context) error
	end   func(standIn, *endingVM, *halt)
	saved bool
	log   string
	want  string
}

func superviseCases() map[string]superviseCase {
	const forcing = "forcing the VM to stop\n"

	return map[string]superviseCase{
		"a save that works": {
			saves, func(_ standIn, _ *endingVM, h *halt) { h.stop() }, true,
			forcing, "",
		},
		"a save that fails": {
			fails, func(_ standIn, _ *endingVM, h *halt) { h.stop() }, false,
			"save: the disk is full\n" + forcing, "",
		},
		"a kill": {
			saves, func(_ standIn, _ *endingVM, h *halt) { h.request(true, nil) }, false,
			forcing, "",
		},
		"a kill during a save": {
			hangs, func(_ standIn, _ *endingVM, h *halt) {
				h.stop()
				time.AfterFunc(100*time.Millisecond, h.force)
			}, false,
			forcing, "",
		},
		"the guest goes away": {
			saves, func(guest standIn, _ *endingVM, _ *halt) { close(guest.ended) }, false,
			"ending the VM: the guest is gone\n" + forcing,
			"the workload ended: the guest is gone",
		},
		"the VM ends": {
			saves, func(_ standIn, vm *endingVM, _ *halt) {
				vm.exited <- workloads.VMExit{Status: 0, Reason: workloads.VMStopped}
			}, false,
			"ending the VM: the VM ended by itself\n",
			"the workload ended: the VM ended by itself",
		},
	}
}

func TestSuperviseEnds(t *testing.T) {
	t.Parallel()

	for name, test := range superviseCases() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, test.run)
		})
	}
}

func (test superviseCase) run(t *testing.T) {
	guest := guestThat(test.save)
	machine := newEndingVM()
	stopping := newHalt()

	var log strings.Builder

	test.end(guest, machine, stopping)

	err := supervise(machine, guest, stopping, &log)

	got := ""
	if err != nil {
		got = err.Error()
	}

	if got != test.want || !machine.destroyed.Load() || stopping.saved != test.saved ||
		log.String() != test.log {
		t.Fatalf("%v, saved %v: %s", err, stopping.saved, log.String())
	}
}

// Safety: a guest's connection that ends is reported as what it was, and never leaves the machine running: the
// hypervisor's end, which the proxy can see first, a stop, or a connection that broke while the machine ran.
func TestSuperviseDecidesWhyTheConnectionEnded(t *testing.T) {
	t.Parallel()

	const soon = lastLimit / 100

	for name, test := range map[string]struct {
		then func(*endingVM, *halt)
		want string
		took time.Duration
	}{
		"the hypervisor failed": {
			func(machine *endingVM, _ *halt) {
				time.AfterFunc(soon, func() {
					machine.exited <- workloads.VMExit{Status: 137, Reason: workloads.VMFailed}
				})
			}, "the workload ended: " + errVMFailed.Error(), soon,
		},
		"the VM powered off": {
			func(machine *endingVM, _ *halt) {
				machine.exited <- workloads.VMExit{Status: 0, Reason: workloads.VMStopped}
			}, "the workload ended: the VM ended by itself", 0,
		},
		"a stop": {
			func(_ *endingVM, stopping *halt) { time.AfterFunc(soon, stopping.stop) },
			"", lastLimit,
		},
		"a broken connection": {
			func(*endingVM, *halt) {},
			"the workload ended: the guest's connection ended", lastLimit,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				machine, stopping := newEndingVM(), newHalt()
				guest := guestThat(fails)
				guest.why = ErrDisconnected

				close(guest.ended)
				test.then(machine, stopping)

				began := time.Now()
				err := supervise(machine, guest, stopping, io.Discard)

				got := ""
				if err != nil {
					got = err.Error()
				}

				if got != test.want || !machine.destroyed.Load() || time.Since(began) != test.took {
					t.Fatalf("%q after %s", got, time.Since(began))
				}
			})
		})
	}
}

// Liveness: after the VM has ended, the proxy gets until lastLimit to send the last that it has, and no longer.
func TestSuperviseWaitsForTheProxysLastWords(t *testing.T) {
	t.Parallel()

	const soon = lastLimit / 100

	for name, test := range map[string]struct {
		ends bool
		took time.Duration
	}{
		"a proxy that's done":  {true, soon},
		"a proxy that says on": {false, lastLimit},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				machine, stopping := newEndingVM(), newHalt()
				guest := guestThat(saves)

				machine.exited <- workloads.VMExit{Status: 0, Reason: workloads.VMStopped}

				if test.ends {
					time.AfterFunc(soon, func() { close(guest.ended) })
				}

				var stopped atomic.Bool

				context.AfterFunc(stopping.forced, func() { stopped.Store(true) })

				began := time.Now()

				time.AfterFunc(test.took/2, func() {
					if stopped.Load() {
						t.Error("the session was cut before its end")
					}
				})

				_ = supervise(machine, guest, stopping, io.Discard)

				if time.Since(began) != test.took {
					t.Fatalf("it took %s", time.Since(began))
				}

				synctest.Wait()
			})
		})
	}
}

// Safety: a guest that powers off after its wait isn't forced. Liveness: a guest
// that hangs is forced, once powerLimit is over.
func TestSuperviseWaitsForPowerOff(t *testing.T) {
	t.Parallel()

	// After its wait, the guest's init and kernel still need time to turn off.
	const powerOff = 2 * guestapi.ShutdownLinger

	for name, test := range map[string]struct {
		powersOff bool
		log       string
		took      time.Duration
	}{
		"a guest that powers off": {true, "", powerOff},
		"a guest that hangs":      {false, "forcing the VM to stop\n", powerLimit},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				machine, stopping := newEndingVM(), newHalt()
				guest := guestThat(func(context.Context) error {
					if test.powersOff {
						time.AfterFunc(powerOff, func() {
							machine.exited <- workloads.VMExit{Status: 0, Reason: workloads.VMStopped}
						})
					}

					return nil
				})

				var log strings.Builder

				stopping.stop()

				began := time.Now()
				err := supervise(machine, guest, stopping, &log)
				took := time.Since(began)

				if err != nil || !stopping.saved || !machine.destroyed.Load() ||
					log.String() != test.log || took != test.took {
					t.Fatalf("%v, saved %v, after %v: %q", err, stopping.saved, took, log.String())
				}
			})
		})
	}
}

func TestSuperviseNamesTheVM(t *testing.T) {
	t.Parallel()

	for range 20 {
		guest := guestThat(saves)
		machine := newEndingVM()

		close(guest.ended)

		machine.exited <- workloads.VMExit{Status: -1, Reason: workloads.VMFailed}

		err := supervise(machine, guest, newHalt(), io.Discard)
		if !errors.Is(err, errEnded) || !errors.Is(err, errVMFailed) {
			t.Fatal(err)
		}
	}
}

func TestMachineChecksScratch(t *testing.T) {
	var plan boot

	plan.Assets, plan.Templates = t.TempDir(), t.TempDir()
	sizes := workloads.DiskSizes{Workspace: 64 << 30, Scratch: 32 << 30}
	plan.Spec.Resources.Disks = sizes

	err := errors.Join(PrepareDisks(plan.Templates),
		os.WriteFile(filepath.Join(plan.Assets, baseDisk), nil, privateFile))
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(t.TempDir())

	spec, err := plan.machine(t.Context())
	if err != nil {
		t.Fatalf("empty disks: %q, %v", spec.CommandLine, err)
	}

	if spec.GuestPort != controlPort {
		t.Fatalf("guest port %d, want %d", spec.GuestPort, controlPort)
	}

	for _, argument := range []string{
		" afakt.scratch.blank=1 ", " afakt.packs=none ",
		fmt.Sprintf(" afakt.scratch=%d ", sizes.Scratch), fmt.Sprintf(" afakt.work=%d ", sizes.Workspace),
	} {
		if !strings.Contains(spec.CommandLine, argument) {
			t.Fatalf("empty disks: %q is missing %q", spec.CommandLine, argument)
		}
	}

	checkSigned(t, plan, spec)

	writeLate(t, filepath.Join(plan.Templates, scratchDisk))
	t.Chdir(t.TempDir())

	spec, err = plan.machine(t.Context())
	if !errors.Is(err, errScratch) || spec.Disks != nil {
		t.Fatalf("a scratch disk with data: %+v, %v", spec, err)
	}
}

func checkSigned(t *testing.T, plan boot, spec workloads.Machine) {
	t.Helper()

	err := os.WriteFile(filepath.Join(plan.Assets, "initrd"), nil, privateFile)
	_, signErr := sign(&spec)
	folder, folderErr := os.Stat(bootDir)
	file, fileErr := os.Stat(spec.Initrd)

	err = errors.Join(err, signErr, folderErr, fileErr)
	private := folder != nil && folder.Mode().Perm() == privateDir &&
		file != nil && file.Mode().Perm() == privateFile && file.Size() > 0

	if err != nil || !private {
		t.Fatal(folder, file, err)
	}

	discardSigned()

	left, err := os.ReadDir(bootDir)
	if err != nil || len(left) != 0 {
		t.Fatalf("left in the folder: %v, %v", left, err)
	}
}

func TestHaltReportsTheSync(t *testing.T) {
	t.Parallel()

	for saved, want := range map[bool]byte{true: savedResult, false: 'u'} {
		stopping := newHalt()
		local, remote := net.Pipe()

		go stopping.request(false, local)

		var reply [2]byte

		_, err := io.ReadFull(remote, reply[:1])

		<-stopping.stopped.Done()

		settled := make(chan struct{})

		go func() { stopping.settle(saved); close(settled) }()

		if err == nil {
			_, err = io.ReadFull(remote, reply[1:])
		}

		if err != nil || reply != [2]byte{'S', want} || stopping.forced.Err() != nil {
			t.Fatalf("saved %v: %q, %v", saved, reply, err)
		}

		<-settled

		_ = remote.SetReadDeadline(time.Now().Add(stopLimit))

		go func() { stopping.request(false, local); _ = local.Close() }()

		count, err := remote.Read(reply[:])
		if count != 0 || !errors.Is(err, io.EOF) {
			t.Fatalf("after the end: %q, %v", reply[:count], err)
		}

		_ = remote.Close()
	}
}

func TestKillDuringShutdown(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		stopping := newHalt()
		request := make([]byte, control.KeySize+1)
		request[control.KeySize] = 'S'

		local, remote := net.Pipe()

		t.Cleanup(func() { _ = remote.Close() })

		go control.Authenticate(local, request[:control.KeySize], func(conn net.Conn, opcode byte) {
			handleRequest(conn, opcode, stopping.request)
		})

		var ack [1]byte

		_, err := remote.Write(request)
		if err == nil {
			_, err = io.ReadFull(remote, ack[:])
		}

		if err != nil || ack[0] != 'S' {
			t.Fatalf("shutdown answer %q, %v", ack, err)
		}

		<-stopping.stopped.Done()
		stopping.request(true, nil)
		<-stopping.forced.Done()
		stopping.settle(false)
	})
}

func TestBootRecordAllowPrivate(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = root.Close() })

	target := netip.MustParseAddrPort("10.0.0.5:5432")
	for _, allowed := range [][]netip.AddrPort{nil, {target}} {
		var plan boot

		plan.Spec.AllowPrivate = allowed

		err := writeBoot(dir, plan)
		if err != nil {
			t.Fatal(err)
		}

		data, err := root.ReadFile("spec")
		if err != nil || bytes.Contains(data, []byte(`"allow_private"`)) != (len(allowed) > 0) {
			t.Fatalf("allowed=%v: boot record=%s err=%v", allowed, data, err)
		}
	}
}

func TestExitShutdownWait(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const drain = 20 * time.Second

		tried, output := make(chan struct{}), make(chan struct{})
		close(tried)
		time.AfterFunc(drain, func() { close(output) })

		stopped := make(chan time.Time, 1)
		began := time.Now()

		go stopAfterExit(tried, make(chan struct{}), output, func() { stopped <- time.Now() })

		if got := (<-stopped).Sub(began); got != drain {
			t.Fatalf("stopped after %v, want %v", got, drain)
		}
	})
}

func TestTakeGraceful(t *testing.T) {
	t.Parallel()

	ours, theirs := net.Pipe()
	stopping := newHalt()
	attached := attachment{gone: nil, turnOff: nil, claimed: new(atomic.Bool)}

	go takeGraceful(theirs, attached, stopping)

	var ack [1]byte

	_, err := ours.Write([]byte{0})
	if err == nil {
		_, err = io.ReadFull(ours, ack[:])
	}

	<-stopping.stopped.Done()

	if err != nil || ack[0] != graceOp || stopping.forced.Err() != nil {
		t.Errorf("stop: %q, %v", ack, err)
	}
}

type frames struct {
	out    []controlwire.Frame
	stuck  bool
	closed chan struct{}
	mu     sync.Mutex
	got    bytes.Buffer
	ended  bool
}

func (f *frames) ReadFrame() (controlwire.Frame, error) {
	if len(f.out) == 0 {
		var none controlwire.Frame

		return none, io.ErrUnexpectedEOF
	}

	next := f.out[0]
	f.out = f.out[1:]

	if next.Channel == controlwire.Status && !f.stuck {
		<-f.closed
	}

	return next, nil
}

func (f *frames) WriteFrame(frame controlwire.Frame) error {
	if f.stuck {
		<-f.closed

		return io.ErrClosedPipe
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if frame.Channel == controlwire.EndOfInput {
		f.ended = true
		close(f.closed)

		return nil
	}

	_, err := f.got.Write(frame.Payload)

	return errors.Join(err)
}

func (f *frames) Close() error {
	if f.stuck {
		close(f.closed)
	}

	return nil
}

func attaches(process *frames) attachMain {
	return func(
		context.Context, guestv1.AttachParams,
	) (guestv1.AttachResult, control.Tunnel, error) {
		var result guestv1.AttachResult

		return result, process, nil
	}
}

func aProcess(stuck bool) *frames {
	process := new(frames)
	process.stuck, process.closed = stuck, make(chan struct{})
	process.out = []controlwire.Frame{
		{Channel: controlwire.Output, Payload: []byte("hello ")},
		{Channel: controlwire.ErrorOutput, Payload: []byte("oops")},
		{Channel: controlwire.Output, Payload: []byte("world")},
		{Channel: controlwire.Status, Payload: nil},
	}

	return process
}

func TestRunMainStreams(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		dir := t.TempDir()
		size := rapid.SampledFrom([]int{
			0, 1, controlwire.MaxPayload - 1, controlwire.MaxPayload, 3*controlwire.MaxPayload + 7,
		}).Draw(run, "size")
		input := bytes.Repeat([]byte{'a', 'b', 'c'}, size/3+1)[:size]
		write(t, dir, inputFile, string(input))

		process := aProcess(false)

		err := runMain(t.Context(), attaches(process), dir, 8)
		folder := os.DirFS(dir)
		stdout, outErr := fs.ReadFile(folder, stdoutFile)
		stderr, errErr := fs.ReadFile(folder, stderrFile)

		if errors.Join(err, outErr, errErr) != nil || !process.ended ||
			!bytes.Equal(process.got.Bytes(), input) ||
			string(stdout) != "hello wo" || string(stderr) != "oops" {
			run.Fatalf("%v: %d bytes in, %q, %q", err, process.got.Len(), stdout, stderr)
		}
	})
}

func TestRunMainWithoutReading(t *testing.T) {
	t.Parallel()

	empty := aProcess(false)
	err := runMain(t.Context(), attaches(empty), t.TempDir(), keptOutput)

	if err != nil || !empty.ended || empty.got.Len() != 0 {
		t.Errorf("without input: %v, %d bytes", err, empty.got.Len())
	}

	dir := t.TempDir()
	write(t, dir, inputFile, "unread")

	err = runMain(t.Context(), attaches(aProcess(true)), dir, keptOutput)
	if err != nil {
		t.Errorf("never read: %v", err)
	}
}

func TestStorageSizes(t *testing.T) {
	sizes := rapid.Int64Range(diskSize, 64<<30)
	targets := rapid.SampledFrom([]int64{0, diskSize, 32 << 30, 64 << 30, 128 << 30})

	rapid.Check(t, func(draw *rapid.T) {
		var plan boot

		plan.Assets, plan.Templates = t.TempDir(), t.TempDir()

		marked := rapid.Bool().Draw(draw, "marked")
		workBlank := rapid.Bool().Draw(draw, "workBlank")
		srcScratch, srcWork := sizes.Draw(draw, "srcS"), sizes.Draw(draw, "srcW")
		wantScratch, wantWork := targets.Draw(draw, "wantS"), targets.Draw(draw, "wantW")
		workPath := filepath.Join(plan.Templates, workspaceDisk)
		scratchPath := filepath.Join(plan.Templates, scratchDisk)

		err := errors.Join(
			os.WriteFile(filepath.Join(plan.Assets, baseDisk), nil, privateFile),
			writeSparse(scratchPath, srcScratch, true),
			writeSparse(workPath, srcWork, workBlank),
		)
		if marked {
			err = errors.Join(err, os.WriteFile(workPath+newMark, nil, privateFile))
		}

		if err != nil {
			draw.Fatal(err)
		}

		t.Chdir(t.TempDir())

		_, args, err := plan.storage(t.Context(), wantScratch, wantWork)
		if err != nil {
			draw.Fatal(err)
		}

		expScratch, expWork := max(srcScratch, wantScratch), srcWork
		if marked && workBlank {
			expWork = max(srcWork, wantWork)
		}

		fields := strings.Fields(args)
		if !slices.Contains(fields, fmt.Sprintf("afakt.scratch=%d", expScratch)) ||
			!slices.Contains(fields, fmt.Sprintf("afakt.work=%d", expWork)) {
			draw.Fatalf("args %q missing scratch=%d work=%d", args, expScratch, expWork)
		}
	})
}

func writeSparse(path string, size int64, empty bool) error {
	err := errors.Join(os.WriteFile(path, nil, privateFile), os.Truncate(path, size))
	if err != nil || empty {
		return err
	}

	file, err := os.OpenFile(filepath.Clean(path), os.O_RDWR, 0)
	if err != nil {
		return errors.Join(err)
	}

	_, err = file.WriteAt([]byte("fs"), 1024)

	return errors.Join(err, file.Close())
}

func TestStorageCopies(t *testing.T) {
	const size = 4 << 10

	var plan boot

	plan.Templates = t.TempDir()

	t.Chdir(t.TempDir())

	for template, dest := range map[string]string{scratchDisk: scratchDisk, workspaceDisk: workDisk} {
		source := filepath.Join(plan.Templates, template)

		err := writeSparse(source, size, true)
		if err != nil {
			t.Fatal(err)
		}

		disk, err := plan.clone(t.Context(), dest)
		if err != nil {
			t.Fatal(err)
		}

		err = os.WriteFile(disk, []byte("changed"), privateFile)
		if err != nil {
			t.Fatal(err)
		}

		_, replaced := plan.clone(t.Context(), dest)
		blank, blankErr := blankDisk(source)
		data, readErr := os.ReadFile(filepath.Clean(disk))

		if !errors.Is(replaced, os.ErrExist) || !blank || string(data) != "changed" ||
			errors.Join(blankErr, readErr) != nil {
			t.Fatalf("%s: clone: %v, template: %t, %v, copy: %q, %v",
				template, replaced, blank, blankErr, data, readErr)
		}
	}
}

func TestStatus(t *testing.T) {
	t.Parallel()

	if Status(nil) != 0 || Status(errUnrecorded) != unrecorded || Status(errFull) != 1 {
		t.Errorf("unexpected Status values")
	}
}
