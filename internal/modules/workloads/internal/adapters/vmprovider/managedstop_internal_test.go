// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// These tests have no unix fixture, so the Windows job runs them too.

import (
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// socketsFolder is a relative folder of control sockets.
const socketsFolder = "sockets"

// supervised is an instance whose supervisor listens, as one that the worker's
// run 3 booted.
type supervised struct {
	provider Provider
	instance workloads.Folder
	records  *recorder
	stopping *halt
	drops    *atomic.Bool // From here on, it closes each connection without a word.
	ends     func()       // As the supervisor that exits: it lets go of the folder.
}

func supervise3(t *testing.T) supervised {
	t.Helper()

	provider, instance := claimedInstance(t, time.Time{})
	// A whole path can be too long for a socket, so this one is relative to the
	// folder that the test is in.
	provider.Sockets = socketsFolder

	var plan boot

	plan.Managed, plan.Key = true, []byte(rand.Text() + rand.Text())[:control.KeySize]
	plan.Socket = provider.controlSocket(instance.Dir)
	plan.Spec.Labels = map[string]string{idLabel: instance.WorkloadID}

	err := errors.Join(
		writeBoot(instance.Dir, plan),
		writeRecord(atomicfile.Writer{Fail: nil}, instance.Dir, attemptRecord, attempted{
			ManagedInstance: anInstance(), Boot: "b", Run: 3,
		}),
	)
	if err != nil {
		t.Fatal(err)
	}

	records, err := openRecorder(instance.Dir)
	if err != nil {
		t.Fatal(err)
	}

	lock, err := files.TryLock(filepath.Join(instance.Dir, ownerLock), files.Exclusive)
	if err != nil {
		t.Fatal(err)
	}

	stopping := newHalt()

	var drops atomic.Bool

	closeSocket, err := plan.listen(func(conn net.Conn, opcode byte) {
		if !drops.Load() && !otherKind(opcode, plan.Managed) {
			take(conn, opcode, newReception(), new(mainGate), records, stopping)
		}
	})
	if err != nil {
		t.Fatal(err)
	}

	ends := sync.OnceFunc(func() {
		closeSocket()

		_ = lock.Unlock()
	})
	t.Cleanup(ends)

	return supervised{
		provider: provider, instance: instance, records: records, stopping: stopping,
		drops: &drops, ends: ends,
	}
}

// Safety: an earlier run never stops a workload or ends its supervisor. Liveness: a
// newer run stops it, named with the worker of the folder, and is recorded.
func TestEarlierRunCannotStop(t *testing.T) {
	t.Chdir(t.TempDir())

	running := supervise3(t)
	provider, instance := running.provider, running.instance
	worker := anIntent().WorkerID

	err := provider.Stop(t.Context(), instance, 2, 0)
	if !errors.Is(err, errRefused) {
		t.Errorf("an earlier run: Stop() = %v, want %v", err, errRefused)
	}

	if running.stopping.stopped.Err() != nil {
		t.Fatal("a refused worker stopped the workload")
	}

	wantTaken(t, running.records, false)

	go func() { <-running.stopping.stopped.Done(); running.ends() }()

	err = provider.Stop(t.Context(), instance, 5, time.Second)
	if err != nil || running.stopping.stopped.Err() == nil {
		t.Fatalf("Stop() of a newer run = %v", err)
	}

	data, err := os.ReadFile(filepath.Join(instance.Dir, runRecord))
	claim, _, claimErr := running.records.claim()

	if errors.Join(err, claimErr) != nil || string(data) != "5" || claim.Run != 5 {
		t.Errorf("run on disk = %q, claim run = %d, %v",
			data, claim.Run, errors.Join(err, claimErr))
	}

	if running.records.accept(worker, 4) {
		t.Error("an earlier run was accepted after run 5")
	}

	wantTaken(t, running.records, true)
}

// wantTaken fails unless the records say whether a later run has taken the boot over.
func wantTaken(t *testing.T, records *recorder, want bool) {
	t.Helper()

	if run, taken := records.takenOver(); taken != want {
		t.Errorf("takenOver() = %d, %t, want %t", run, taken, want)
	}
}

// Safety: the instance of a supervisor that runs keeps the worker's slot, and
// another reservation of the folder takes nothing over. Liveness: a new worker finds
// the supervisor from the folders alone, and takes it over, also a second time.
func TestNewWorkerAdoptsTheSupervisor(t *testing.T) {
	t.Chdir(t.TempDir())

	running := supervise3(t)

	// The new worker has only its folders: nothing from the run that booted.
	later := managedProvider(t)
	later.State, later.Sockets = running.provider.State, running.provider.Sockets

	found := later.Instances(t.Context())
	if len(found.Instances) != 1 || len(found.Unread) != 0 {
		t.Fatalf("found %+v", found)
	}

	instance := found.Instances[0]
	if !instance.Held || !instance.Claimed || !instance.TakesRoom() {
		t.Errorf("a new worker sees a free slot: %+v", instance)
	}

	err := errors.Join(
		later.Adopt(t.Context(), instance, 4),
		later.Adopt(t.Context(), instance, 4),
	)
	data, readErr := os.ReadFile(filepath.Join(instance.Dir, runRecord))
	claim, _, claimErr := running.records.claim()

	if errors.Join(err, readErr, claimErr) != nil || string(data) != "4" || claim.Run != 4 {
		t.Errorf("run on disk = %q, claim run = %d, %v",
			data, claim.Run, errors.Join(err, readErr, claimErr))
	}

	refusedAdoptions(t, later, instance)
}

// refusedAdoptions has an earlier run, another worker, and a call for another
// reservation of the folder try to take over what run 4 has.
func refusedAdoptions(t *testing.T, later Provider, instance workloads.Folder) {
	t.Helper()

	err := later.Adopt(t.Context(), instance, 3)
	if !errors.Is(err, errRefused) || !errors.Is(err, workloads.ErrRunSuperseded) {
		t.Errorf("Adopt() of an earlier run = %v, want %v", err, errRefused)
	}

	handle, err := later.reach(instance)
	if err != nil || handle == nil {
		t.Fatal(err)

		return
	}

	other := caller{
		Worker: strings.Replace(anIntent().WorkerID, "01kc", "01kd", 1), Run: 9, Grace: 0,
	}

	err = handle.call(t.Context(), adoptOp, other)
	if !errors.Is(err, errRefused) {
		t.Errorf("a take-over by another worker = %v, want %v", err, errRefused)
	}

	instance.Reservation++

	err = later.Adopt(t.Context(), instance, 4)
	if !errors.Is(err, errOtherInstance) {
		t.Errorf("Adopt() of another reservation = %v", err)
	}
}

// Liveness: a supervisor that drops each connection, can't read the request, or
// answers with an unknown byte doesn't refuse the stop, which ends it.
func TestStopEndsASupervisorThatDrops(t *testing.T) {
	t.Chdir(t.TempDir())

	running := supervise3(t)
	running.drops.Store(true)

	theirs, ours := net.Pipe()

	go func() {
		takeGraceful(theirs, new(mainGate), running.records, running.stopping)

		_ = theirs.Close()
	}()

	_, err := ours.Write([]byte("?"))
	answer, readErr := io.ReadAll(ours)

	if errors.Join(err, readErr) != nil || len(answer) != 0 {
		t.Errorf("a request that can't be read got %q, %v", answer, errors.Join(err, readErr))
	}

	// The write of the request itself can fail, too.
	handle, err := running.provider.reach(running.instance)
	if err != nil || handle == nil {
		t.Fatal(err)

		return
	}

	// By then the supervisor has given up on the key, and closed.
	handle.dialed = func() { time.Sleep(answerLimit + answerLimit/2) }

	var sender caller

	err = handle.askGraceful(t.Context(), sender)
	if err == nil || errors.Is(err, errRefused) {
		t.Errorf("askGraceful() = %v, want a failure that's no refusal", err)
	}

	// Nor is an answer that the worker doesn't know.
	silentControlSocket(t, "odd", []byte{'X'}, nil)

	handle.socket, handle.dialed = "odd", nil

	err = handle.askGraceful(t.Context(), sender)
	if err == nil || errors.Is(err, errRefused) {
		t.Errorf("an unknown answer: askGraceful() = %v, want no refusal", err)
	}

	standsIn(t, running)

	err = running.provider.Stop(t.Context(), running.instance, 5, 0)
	if err != nil {
		t.Fatalf("Stop() = %v", err)
	}
}

// standsIn starts this test binary as the supervisor's process, which lets go of
// the folder as it ends.
func standsIn(t *testing.T, running supervised) {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	supervisor := new(exec.Cmd)
	supervisor.Path, supervisor.Args = self, []string{self}

	supervisor.Env = append(os.Environ(), slotHolder+"=1")

	input, err := supervisor.StdinPipe()
	if err == nil {
		err = supervisor.Start()
	}

	if err == nil {
		err = recordProcess(running.instance.Dir, supervisor.Process.Pid)
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = input.Close() })

	go func() { _ = supervisor.Wait(); running.ends() }()
}

// Safety: a failure to write the run record doesn't refuse a newer run's stop,
// and shows up in runFailure. Another worker or none is refused. A nil recorder
// accepts nothing and has no failure.
func TestAcceptRunRecordFailure(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)
	rec := recorderOf(dir)
	rec.worker = anIntent().WorkerID
	rec.writer.Fail = func(atomicfile.Step, string) error { return os.ErrPermission }

	if !rec.accept(rec.worker, rec.run+1) {
		t.Fatal("a full disk refused a newer run")
	}

	if !errors.Is(rec.runFailure(), os.ErrPermission) || rec.newestRun() != 2 {
		t.Errorf("run = %d, failure = %v", rec.newestRun(), rec.runFailure())
	}

	other := strings.Replace(rec.worker, "01kc", "01kd", 1)
	if rec.accept(other, 9) || rec.accept("", 9) {
		t.Error("another worker was accepted")
	}

	var none *recorder
	if none.accept(rec.worker, 1) || none.runFailure() != nil {
		t.Error("a nil recorder accepted a run or reported a failure")
	}
}
