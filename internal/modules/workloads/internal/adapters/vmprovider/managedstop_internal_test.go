// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// These tests have no unix fixture, so the Windows job runs them too.

import (
	"crypto/rand"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// socketsFolder is a relative folder of control sockets.
const socketsFolder = "sockets"

// aWorker is the worker of anIntent in its run with this number.
func aWorker(run int64) workloads.Claim {
	var worker workloads.Claim

	worker.WorkerID, worker.Run = anIntent().WorkerID, run

	return worker
}

// supervised is an instance whose supervisor listens, as one that the worker's
// run 3 booted.
type supervised struct {
	provider Provider
	instance workloads.Folder
	records  *recorder
	stopping *halt
	ends     func() // As the supervisor that exits: it lets go of the folder.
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

	var attached attachment

	closeSocket, err := plan.listen(func(conn net.Conn, opcode byte) {
		if !otherKind(opcode, plan.Managed) {
			take(conn, opcode, newReception(), attached, records, stopping)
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
		provider: provider, instance: instance, records: records, stopping: stopping, ends: ends,
	}
}

// Safety: an earlier run, another worker, or an unnamed caller never stops a
// workload or ends its supervisor. Liveness: a current or newer run stops it and
// is recorded.
func TestEarlierRunCannotStop(t *testing.T) {
	t.Chdir(t.TempDir())

	running := supervise3(t)
	provider, instance := running.provider, running.instance

	other := aWorker(9)
	other.WorkerID = strings.Replace(other.WorkerID, "01kc", "01kd", 1)

	var nobody workloads.Claim

	for name, sender := range map[string]workloads.Claim{
		"an earlier run": aWorker(2), "another worker": other, "nobody": nobody,
	} {
		err := provider.Stop(t.Context(), instance, sender, 0)
		if !errors.Is(err, errRefused) {
			t.Errorf("%s: Stop() = %v, want %v", name, err, errRefused)
		}
	}

	if running.stopping.stopped.Err() != nil {
		t.Fatal("a refused worker stopped the workload")
	}

	go func() { <-running.stopping.stopped.Done(); running.ends() }()

	err := provider.Stop(t.Context(), instance, aWorker(5), time.Second)
	if err != nil || running.stopping.stopped.Err() == nil {
		t.Fatalf("Stop() of a newer run = %v", err)
	}

	data, err := os.ReadFile(filepath.Join(instance.Dir, runRecord))
	claim, _, claimErr := running.records.claim()

	if errors.Join(err, claimErr) != nil || string(data) != "5" || claim.Run != 5 {
		t.Errorf("run on disk = %q, claim run = %d, %v",
			data, claim.Run, errors.Join(err, claimErr))
	}

	if running.records.accept(aWorker(4).WorkerID, 4) {
		t.Error("an earlier run was accepted after run 5")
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
		later.Adopt(t.Context(), instance, aWorker(4)),
		later.Adopt(t.Context(), instance, aWorker(4)),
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

	other := aWorker(9)
	other.WorkerID = strings.Replace(other.WorkerID, "01kc", "01kd", 1)

	for _, sender := range []workloads.Claim{aWorker(3), other} {
		err := later.Adopt(t.Context(), instance, sender)
		if !errors.Is(err, errRefused) {
			t.Errorf("Adopt() of %+v = %v, want %v", sender, err, errRefused)
		}
	}

	instance.Reservation++

	err := later.Adopt(t.Context(), instance, aWorker(4))
	if !errors.Is(err, errOtherInstance) {
		t.Errorf("Adopt() of another reservation = %v", err)
	}
}

// Safety: a failure to write the run record doesn't refuse a newer run's stop,
// and shows up in runFailure. A nil recorder accepts nothing and has no failure.
func TestAcceptRunRecordFailure(t *testing.T) {
	t.Parallel()

	provider := managedProvider(t)
	dir := managedFolder(t, provider, profileOwner)
	rec := recorderOf(dir)
	rec.worker = aWorker(1).WorkerID
	rec.writer.Fail = func(atomicfile.Step, string) error { return os.ErrPermission }

	if !rec.accept(rec.worker, rec.run+1) {
		t.Fatal("a full disk refused a newer run")
	}

	if !errors.Is(rec.runFailure(), os.ErrPermission) || rec.newestRun() != 2 {
		t.Errorf("run = %d, failure = %v", rec.newestRun(), rec.runFailure())
	}

	var none *recorder
	if none.accept(rec.worker, 1) || none.runFailure() != nil {
		t.Error("a nil recorder accepted a run or reported a failure")
	}
}
