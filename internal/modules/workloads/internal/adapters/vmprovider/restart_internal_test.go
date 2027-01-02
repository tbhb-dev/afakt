// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// A workload from the server runs on while its worker stops and starts again:
// docs/src/requirements/worker/restart-keeps-workloads.yaml. A real worker process
// boots a real supervisor, whose machine and guest stand in, and is killed.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor/hypervisortest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

const (
	workerProcess = "AFAKT_TEST_WORKER" // Set, the test is the worker's program.
	// bootsFile, in the folder, has a supervisor with a stand-in machine count its boots.
	bootsFile  = "boots"
	finishFile = "finish" // The output of the main process, which ends once it's there.
)

// superviseStandIn is the supervisor's program in a folder of the tests.
func superviseStandIn() int {
	_, err := os.Stat(bootsFile)
	if err != nil {
		return superviseWithoutAMachine()
	}

	machine := newEndingVM()
	err = Serve(func(_ context.Context, boot Boot) (Session, error) {
		created := boot.Created()
		if created != nil || !boot.OnAttach() {
			return nil, errors.Join(errGone, created)
		}

		boot.Ran()

		go finishMain(boot.Exited)

		boots, err := os.OpenFile(bootsFile, os.O_APPEND|os.O_WRONLY, privateFile)
		if err == nil {
			_, err = boots.WriteString("boot\n")
			err = errors.Join(err, boots.Close())
		}

		// A save powers the machine off.
		guest := guestThat(func(context.Context) error {
			machine.exited <- workloads.VMExit{Status: 0, Reason: workloads.VMStopped}

			return nil
		})

		return fixtureSession{standIn: guest, exited: boot.Exited, signaled: nil}, err
	}, func(string) hypervisor.Driver {
		return hypervisortest.Driver{None: hypervisor.None{}, Machine: machine}
	})

	return Status(err)
}

// finishMain ends the main process, with its output, once the test says so.
func finishMain(exited func(int)) {
	for os.Rename(finishFile, stdoutFile) != nil {
		time.Sleep(retryDelay)
	}

	exited(0)
}

// actAsWorker boots a workload, says where its folders are, and waits for its end.
func actAsWorker(t *testing.T) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	// The supervisor ends at the deadline even if the new worker can't reach it.
	deadline, _ := ctx.Deadline()
	provider, instance := prepareLaunch(t, deadline)
	write(t, instance.Dir, bootsFile, "")

	// Without the variable, the test is the worker: its job forbids breakaway.
	forbidden := os.Getenv(workerProcess) == ""
	if forbidden {
		provider.leave = nil
	}

	err := provider.RunInstance(ctx, instance, 1, free, signingAccess(t, instance.WorkloadID))
	switch {
	case forbidden && errors.Is(err, workloads.ErrNoBreakaway):
		t.Log("not shown here: a workload survives its worker, as this job forbids breakaway")

		return
	case forbidden || err != nil:
		t.Fatalf("the launch ended with %v; in a job without breakaway: %v", err, forbidden)
	}

	_, _ = fmt.Println("up", provider.State, provider.Sockets)

	<-ctx.Done()
}

// killedWorker runs a worker's program that boots a workload, and kills it with all
// of its process group, as a stop of its service does. It returns its folders.
func killedWorker(ctx context.Context, t *testing.T) Provider {
	t.Helper()

	self, selfErr := os.Executable() // The start fails with this error.

	worker := exec.CommandContext(context.WithoutCancel(ctx), "./self",
		"-test.run=^TestWorkloadOutlivesItsKilledWorker$")
	worker.Path, worker.Args[0], worker.Err = self, self, selfErr

	worker.Env, worker.Stderr = append(os.Environ(), workerProcess+"=1"), os.Stderr

	osdrivers.GroupAsService(worker)

	output, err := worker.StdoutPipe()
	if err == nil {
		err = process.Start(worker)
	}

	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		_ = process.KillGroup(ctx, worker.Process.Pid)
		_ = worker.Wait()
	}()

	reader := bufio.NewReader(output)
	line, err := reader.ReadString('\n')

	said := strings.Fields(line)
	if err != nil || len(said) != 3 || said[0] != "up" {
		// A worker that failed says why, and then ends by itself.
		rest, _ := io.ReadAll(reader)
		t.Fatalf("the worker said, %v:\n%s%s", err, line, rest)
	}

	later := managedProvider(t)
	later.State, later.Sockets = said[1], said[2]

	// The killed worker can't remove its folder for the sockets.
	t.Cleanup(func() { _ = os.RemoveAll(later.Sockets) })

	return later
}

// Liveness: a workload goes on in the same supervisor while its worker is killed, a
// new worker takes it over and reaches its guest, and once it has ended without
// being asked to, the folder has its outcome and output. Safety: it boots once.
// In a job that forbids breakaway, as Bazel's on Windows does, no supervisor can
// leave the job, so the test only wants the worker refused.
func TestWorkloadOutlivesItsKilledWorker(t *testing.T) {
	t.Parallel()

	if os.Getenv(workerProcess) != "" || jobForbidsBreakaway(t, os.Args[0]) {
		actAsWorker(t)

		return
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	later := killedWorker(ctx, t)

	instance := onlyInstance(t, later)

	handle, err := later.reach(instance)
	if err == nil {
		t.Cleanup(func() {
			_ = handle.signalRecorded(context.WithoutCancel(ctx), (*os.Process).Kill)
		})

		err = errors.Join(later.Adopt(ctx, instance, 2), handle.health(ctx))
	}

	if err != nil || !instance.Held {
		t.Fatalf("the new worker can't take the workload over: %+v, %v", instance, err)
	}

	write(t, instance.Dir, finishFile, "built\n")

	for ctx.Err() == nil && !onlyInstance(t, later).Gone {
		time.Sleep(retryDelay)
	}

	checkEnded(t, later)
}

// checkEnded wants the end of a command that ran to its end, from one boot.
func checkEnded(t *testing.T, later Provider) {
	t.Helper()

	ended := onlyInstance(t, later)
	result, decided := ended.Result()

	if !decided || !ended.Gone || result.ExitCode == nil || *result.ExitCode != 0 {
		t.Fatalf("the workload's end = %+v, %+v", ended, result)
	}

	stdout, err := later.OpenOutput(ended, workloads.Stdout)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = stdout.Close() }()

	output, err := io.ReadAll(stdout)
	booted, bootErr := os.ReadFile(ended.Dir + "/" + bootsFile)

	err = errors.Join(err, bootErr)
	if err != nil || string(output) != "built\n" || string(booted) != "boot\n" {
		t.Errorf("output %q, boots %q, %v", output, booted, err)
	}
}

// Safety: a stop of the worker during a boot sends the supervisor no kill.
func TestStoppedWorkerLeavesTheBootAlone(t *testing.T) {
	t.Chdir(t.TempDir())

	handle := new(guest)
	handle.dir, handle.done = ".", make(chan struct{})
	handle.key, handle.socket = make([]byte, control.KeySize), "control"

	listener, err := sockets.Listen(t.Context(), handle.socket)
	if err != nil || listener == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = listener.Close() })

	var killed atomic.Bool // The first kill sets it.

	go control.Accept(t.Context(), listener, handle.key, io.Discard, func(_ net.Conn, opcode byte) {
		killed.CompareAndSwap(false, opcode == 'K')
	})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// A kill waits for the supervisor's answer, so it has arrived by the return.
	err = handle.ready(ctx, time.Minute)
	if !errors.Is(err, context.Canceled) || killed.Load() {
		t.Fatalf("ready() = %v, and a kill arrived: %v", err, killed.Load())
	}
}
