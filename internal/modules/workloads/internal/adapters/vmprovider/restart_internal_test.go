// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// A workload from the server runs on while its worker stops and starts again:
// docs/src/requirements/worker/restart-keeps-workloads.yaml. These tests have no
// unix fixture, so the Windows job runs them too.

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// aWorker is the worker of anIntent in its run with this number.
func aWorker(run int64) workloads.Claim {
	var worker workloads.Claim

	worker.WorkerID, worker.Run = anIntent().WorkerID, run

	return worker
}

// supervised is an instance whose supervisor listens, as one that the worker's
// run 3 booted and left running.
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

	// A whole path can be too long for a socket, so this one is relative.
	t.Chdir(t.TempDir())

	provider.Sockets = "sockets"

	var plan boot

	plan.Managed, plan.Key = true, []byte(rand.Text() + rand.Text())[:control.KeySize]
	plan.Socket = provider.controlSocket(instance.Dir)
	plan.Spec.Labels = map[string]string{idLabel: instance.WorkloadID}

	err := errors.Join(
		writeBoot(instance.Dir, plan),
		writeRecord(atomicfile.Writer{Fail: nil}, instance.Dir, attemptRecord, attempted{
			marked: marked{ManagedInstance: anInstance(), Boot: "b"}, Run: 3,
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

	stopping, gate := newHalt(), new(mainGate)

	closeSocket, err := plan.listen(func(conn net.Conn, opcode byte) {
		if !otherKind(opcode, plan.Managed) {
			take(conn, opcode, newReception(), gate, records, stopping)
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

// Safety: the instance of a supervisor that runs keeps the worker's slot. Liveness:
// a new worker finds it and its control socket from the folders alone.
func TestNewWorkerFindsTheSupervisor(t *testing.T) {
	running := supervise3(t)

	// The new worker has only its folders: nothing from the run that booted.
	later := managedProvider(t)
	later.State, later.Sockets = running.provider.State, running.provider.Sockets

	found := later.Instances(t.Context())
	if len(found.Instances) != 1 || len(found.Unread) != 0 {
		t.Fatalf("found %+v", found)
	}

	instance := found.Instances[0]
	if !instance.Held || !instance.TakesRoom() || instance.Unbooted {
		t.Errorf("a new worker sees a free slot: %+v", instance)
	}

	err := later.Adopt(t.Context(), instance, aWorker(4))
	if err != nil {
		t.Fatalf("Adopt() = %v", err)
	}

	data, err := os.ReadFile(filepath.Join(instance.Dir, runRecord))
	if err != nil || string(data) != "4" {
		t.Errorf("the run on disk = %q, %v; want 4", data, err)
	}

	// The same run may say so again, and the supervisor's next call to the server
	// names it.
	err = later.Adopt(t.Context(), instance, aWorker(4))
	claim, _, claimErr := running.records.claim()

	if errors.Join(err, claimErr) != nil || claim.Run != 4 {
		t.Errorf("run %d, %v", claim.Run, errors.Join(err, claimErr))
	}
}

// Safety: an earlier run, or another worker, never takes a workload over, stops
// it, or ends its supervisor. Liveness: the newest run stops it.
func TestEarlierRunCannotStop(t *testing.T) {
	running := supervise3(t)
	provider, instance := running.provider, running.instance

	err := provider.Adopt(t.Context(), instance, aWorker(5))
	if err != nil {
		t.Fatal(err)
	}

	other := aWorker(9)
	other.WorkerID = strings.Replace(other.WorkerID, "01kc", "01kd", 1)

	for name, sender := range map[string]workloads.Claim{
		"an earlier run": aWorker(4), "another worker": other,
	} {
		adopted := provider.Adopt(t.Context(), instance, sender)
		stopped := provider.Stop(t.Context(), instance, sender, 0)

		if !errors.Is(adopted, errRefused) || !errors.Is(stopped, errRefused) {
			t.Errorf("%s: adopt = %v, stop = %v; want %v", name, adopted, stopped, errRefused)
		}
	}

	if running.stopping.stopped.Err() != nil {
		t.Fatal("a refused worker stopped the workload")
	}

	go func() { <-running.stopping.stopped.Done(); running.ends() }()

	err = provider.Stop(t.Context(), instance, aWorker(5), time.Second)
	if err != nil || running.stopping.stopped.Err() == nil {
		t.Fatalf("Stop() of the newest run = %v", err)
	}
}

// Safety: an end of the worker's run, as at a stop of the worker during a boot,
// leaves the supervisor alone.
func TestStoppedWorkerLeavesTheBootAlone(t *testing.T) {
	t.Parallel()

	handle := new(guest)
	handle.dir, handle.done = t.TempDir(), make(chan struct{})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// A kill would be a request to the supervisor, which counts itself here.
	err := handle.ready(ctx, time.Minute)
	if !errors.Is(err, context.Canceled) || handle.kills.Load() != 0 || handle.stops.Load() != 0 {
		t.Fatalf("ready() = %v with %d kills, %d stops", err, handle.kills.Load(), handle.stops.Load())
	}
}

// limited returns the records of a claimed instance with these limits.
func limited(t *testing.T, deadline, expires time.Time) *recorder {
	t.Helper()

	provider := managedProvider(t)
	rec := recorderOf(managedFolder(t, provider, profileOwner))

	record := claimed{ManagedInstance: rec.boot.ManagedInstance, Deadline: deadline, ExpiresAt: expires}

	data := filepath.Join(rec.dir, claimRecord)

	err := errors.Join(os.Remove(data), writeRecord(provider.records, rec.dir, claimRecord, record))
	if err != nil {
		t.Fatal(err)
	}

	return rec
}

// Safety: without a worker, a workload never ends before its limit. Liveness: at
// its deadline or time to live, the supervisor stores why, and ends it.
func TestSupervisorEndsAtItsLimit(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		deadline, expires time.Duration
		ends              time.Duration
		reason            string
	}{
		"a deadline":     {time.Minute, 0, time.Minute, workloads.DeadlineReason},
		"a time to live": {0, 2 * time.Minute, 2 * time.Minute, workloads.ExpiredReason},
		"the earlier":    {time.Hour, time.Minute, time.Minute, workloads.ExpiredReason},
		"no limit":       {0, 0, 0, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				at := func(after time.Duration) time.Time {
					if after == 0 {
						return time.Time{}
					}

					return start.Add(after).UTC().Round(0)
				}

				rec := limited(t, at(test.deadline), at(test.expires))

				var ended []time.Duration

				done := make(chan struct{})
				defer close(done)

				go endAtLimit(done, rec, func(grace time.Duration) {
					if grace == workloads.DefaultTerminationGrace {
						ended = append(ended, time.Since(start))
					}
				})

				time.Sleep(3 * time.Hour)
				synctest.Wait()

				var record caused

				_, err := readRecord(rec.dir, causeRecord, &record)

				switch {
				case err != nil:
					t.Fatal(err)
				case test.reason == "" && len(ended) == 0 && record.Reason == "":
				case len(ended) != 1 || ended[0] != test.ends || record.Reason != test.reason:
					t.Errorf("ended %v for %q; want once after %v for %q",
						ended, record.Reason, test.ends, test.reason)
				}
			})
		})
	}
}

// Safety: a second end with the same grace sends no second TERM and takes no grace
// away, and a stop before the start keeps the process from starting. Liveness: an
// end with less grace kills sooner.
func TestMainGate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		gate, stopping := new(mainGate), newHalt()

		var graces []time.Duration

		end := func(grace time.Duration) {
			graces = append(graces, grace)
			time.Sleep(grace)
		}
		stopping.main.Store(&end)

		if !gate.start() {
			t.Fatal("the main process may not start")
		}

		go gate.endMain(stopping, 10*time.Second) // The limit.

		time.Sleep(time.Second)
		gate.endMain(stopping, 10*time.Second) // The worker's stop for the same limit.

		if stopping.stopped.Err() != nil || len(graces) != 1 {
			t.Fatalf("a second end cut the grace: %v", graces)
		}

		gate.endMain(stopping, 0)

		if stopping.stopped.Err() == nil || len(graces) != 2 {
			t.Fatalf("a kill didn't come sooner: %v", graces)
		}

		time.Sleep(time.Minute) // The first end is over.
	})

	gate, stopping := new(mainGate), newHalt()
	gate.endMain(stopping, time.Minute)

	if gate.start() || stopping.stopped.Err() == nil {
		t.Fatal("a stopped workload may still start its main process")
	}
}
