// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process_test

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/jobobject/host"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

// startPiped starts the child and returns a function that lets it go on and
// reads the line that it answers.
func startPiped(t *testing.T, child *exec.Cmd) func() string {
	t.Helper()

	input, err := child.StdinPipe()
	check(t, err)

	output, err := child.StdoutPipe()
	check(t, err)
	check(t, child.Start())

	return func() string {
		check(t, input.Close())

		answer, _ := bufio.NewReader(output).ReadString('\n')

		return strings.TrimSpace(answer)
	}
}

// A job ends its processes when it closes. A detached child leaves a job that
// allows that, and where the job forbids it, the start fails.
func TestDetachInJob(t *testing.T) {
	t.Parallel()

	const kill = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE

	for _, limits := range []uint32{kill | windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK, kill} {
		job, err := windows.CreateJobObject(nil, nil)
		check(t, err)

		var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION

		info.BasicLimitInformation.LimitFlags = limits
		//nolint:gosec // The library takes these limits only as a bare address.
		_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
		check(t, err)

		helper := command(t, detach)
		answer := startPiped(t, helper)

		var joined error

		check(t, helper.Process.WithHandle(func(member uintptr) {
			joined = windows.AssignProcessToJobObject(job, windows.Handle(member))
		}))
		check(t, joined)

		got := answer()
		// This ends the helper, and whatever it started that's still in the job.
		check(t, windows.CloseHandle(job))

		if limits == kill {
			if got != denied {
				t.Errorf("the parent answered %q; want %q", got, denied)
			}

			continue
		}

		pid, err := strconv.Atoi(got)
		check(t, err)
		// Give the closed job the time to end what it holds.
		time.Sleep(time.Second)

		_, err = process.Identity(t.Context(), pid)
		if err != nil {
			t.Errorf("the detached child ended with its parent's job: %v", err)
		}

		child, err := os.FindProcess(pid)
		check(t, err)
		check(t, child.Kill())
	}
}

func TestGroups(t *testing.T) {
	t.Parallel()

	if !process.Groups() {
		t.Error("Windows ends a group with a job")
	}
}

// What a command started ends when the process that started the command does, whether
// that one is killed or ends by itself.
func TestGroupEndsWithStarter(t *testing.T) {
	t.Parallel()

	for _, kills := range []bool{true, false} {
		helper := command(t, starter)

		input, err := helper.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}

		output, outputErr := helper.StdoutPipe()
		check(t, outputErr)
		check(t, helper.Start())

		grandchild := readPID(t.Context(), t, output)

		if kills {
			check(t, helper.Process.Kill())
		} else if input != nil {
			check(t, input.Close())
		}

		waitGone(t, grandchild)
	}
}

// Without a job, KillGroup ends one process, and not what that one started.
func TestKillGroupWithoutJob(t *testing.T) {
	t.Parallel()

	child := command(t, parent)

	output, err := child.StdoutPipe()
	check(t, err)
	check(t, child.Start())

	grandchild := readPID(t.Context(), t, output)

	// Windows takes these for the same ID, but no process has them.
	check(t, process.KillGroup(t.Context(), child.Process.Pid+1))

	_, err = process.Identity(t.Context(), child.Process.Pid)
	check(t, err)

	check(t, process.KillGroup(t.Context(), child.Process.Pid))
	waitGone(t, child.Process.Pid)
	// Its handle is still open here, and it has ended.
	check(t, process.KillGroup(t.Context(), child.Process.Pid))
	// No process has an ID this high.
	check(t, process.KillGroup(t.Context(), math.MaxInt32-3))
	time.Sleep(time.Second)

	_, err = process.Identity(t.Context(), grandchild)
	check(t, err)
}

// threadHandles opens each thread of the process.
func threadHandles(t *testing.T, pid int) []windows.Handle {
	t.Helper()

	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	check(t, err)

	defer func() { _ = windows.CloseHandle(snapshot) }()

	var (
		entry   windows.ThreadEntry32
		handles []windows.Handle
	)

	entry.Size = uint32(unsafe.Sizeof(entry))

	for err = windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID != uint32(pid) {
			continue
		}

		// A thread can end at any time.
		handle, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err == nil {
			handles = append(handles, handle)
			t.Cleanup(func() { _ = windows.CloseHandle(handle) })
		}
	}

	return handles
}

// waitPaused reports whether the process soon counts as paused, or soon doesn't.
func waitPaused(t *testing.T, pid int, want bool, before func()) bool {
	t.Helper()

	for range 500 {
		before()

		if process.Paused(t.Context(), pid) == want {
			return true
		}

		time.Sleep(10 * time.Millisecond)
	}

	return false
}

// resumeFully takes back each time that the thread was suspended.
func resumeFully(t *testing.T, thread windows.Handle) {
	t.Helper()

	for {
		before, err := windows.ResumeThread(thread)
		check(t, err)

		if before <= 1 {
			return
		}
	}
}

// threadStates says what each thread of the process does, for a test that fails.
func threadStates(t *testing.T, pid int) string {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), "powershell", "-NoProfile", "-Command",
		"(Get-Process -Id "+strconv.Itoa(pid)+").Threads | "+
			`ForEach-Object { "$($_.ThreadState) $($_.WaitReason)" }`).CombinedOutput()

	return fmt.Sprintf("%s%v", out, err)
}

func TestPaused(t *testing.T) {
	t.Parallel()

	child := command(t, sleeper)
	check(t, child.Start())

	pid := child.Process.Pid

	if process.Paused(t.Context(), pid) || process.Paused(t.Context(), os.Getpid()) {
		t.Error("a process that runs counts as paused")
	}

	// A new thread can start while the others stop, so this suspends again each time.
	suspend := func() {
		for _, thread := range threadHandles(t, pid) {
			_, _, _ = suspendThread.Call(uintptr(thread))
		}
	}

	if !waitPaused(t, pid, true, suspend) {
		t.Fatal("a process with every thread suspended doesn't count as paused:\n" +
			threadStates(t, pid))
	}

	if handles := threadHandles(t, pid); len(handles) > 0 {
		resumeFully(t, handles[0])
	}

	if !waitPaused(t, pid, false, func() {}) {
		t.Error("a process with a thread that isn't suspended counts as paused")
	}
}

// A command that only Start may start runs nothing when another way starts it.
func TestGroupStartsSuspended(t *testing.T) {
	t.Parallel()

	child := command(t, sleeper)
	process.Group(child)
	check(t, child.Start())

	if !waitPaused(t, child.Process.Pid, true, func() {}) {
		t.Error("the command runs without its job")
	}
}

var (
	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	suspendThread     = kernel32.NewProc("SuspendThread")
	debugAttach       = kernel32.NewProc("DebugActiveProcess")
	debugDetach       = kernel32.NewProc("DebugActiveProcessStop")
	waitForDebugEvent = kernel32.NewProc("WaitForDebugEvent")
	continueEvent     = kernel32.NewProc("ContinueDebugEvent")
)

// stopInDebugger attaches to the process, and returns when it has stopped at the
// breakpoint that this makes. The function that it returns lets the process run on, and
// each further call answers one more event, which stops the process too.
func stopInDebugger(t *testing.T, pid int, seen *strings.Builder) func() {
	t.Helper()

	const (
		exceptionEvent = 1
		breakpoint     = 0x80000003
		goOn           = 0x00010002 // DBG_CONTINUE.
		limit          = 10_000     // Milliseconds.
	)

	// DEBUG_EVENT: the event's kind and process, its thread, and from the third word on
	// what happened, which for an exception starts with its code.
	var event [32]uint64

	wait := func(milliseconds uintptr) bool {
		done, _, _ := waitForDebugEvent.Call(uintptr(unsafe.Pointer(&event)), milliseconds)

		if done != 0 {
			fmt.Fprintf(seen, " [kind %d thread %d code %#x]",
				uint32(event[0]), uint32(event[1]), uint32(event[2]))
		}

		return done != 0
	}
	next := func() {
		_, _, _ = continueEvent.Call(uintptr(uint32(event[0]>>32)), uintptr(uint32(event[1])), goOn)
	}

	done, _, err := debugAttach.Call(uintptr(pid))
	if done == 0 {
		t.Fatal(err)
	}

	for {
		if !wait(limit) {
			t.Fatal("no breakpoint came")
		}

		if uint32(event[0]) == exceptionEvent && uint32(event[2]) == breakpoint {
			break
		}

		next()
	}

	stopped := true

	return func() {
		if stopped || wait(0) {
			next()

			stopped = false
		}
	}
}

func evidence(t *testing.T, attachOnceMain bool) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	child := command(t, awake)
	output, err := child.StdoutPipe()
	check(t, err)
	check(t, child.Start())

	said := make(chan struct{})

	go func() {
		_, err := bufio.NewReader(output).ReadString('\n')
		if err == nil {
			close(said)
		}
	}()

	if attachOnceMain {
		<-said
	}

	var seen strings.Builder

	pid := child.Process.Pid
	runOn := stopInDebugger(t, pid, &seen)

	defer func() { _, _, _ = debugDetach.Call(uintptr(pid)) }()

	if !waitPaused(t, pid, true, func() {}) {
		var states strings.Builder

		for _, each := range host.Threads(pid) {
			fmt.Fprintf(&states, " (state %d reason %d)", each.State, each.WaitReason)
		}

		mainRan := false

		select {
		case <-said:
			mainRan = true
		default:
		}

		atStop := seen.String()
		seen.Reset()
		runOn()
		runOn()
		t.Errorf(
			"not paused; main ran: %t; threads:%s\nevents until the stop:%s\nevents after it:%s",
			mainRan,
			states.String(),
			atStop,
			seen.String(),
		)
	}

	if !waitPaused(t, pid, false, runOn) {
		t.Error("a process that runs under a debugger counts as paused:\n" + threadStates(t, pid))
	}
}

func TestPausedInDebugger(t *testing.T) {
	t.Parallel()
	evidence(t, false)
}

func TestPausedInDebuggerOnceMain(t *testing.T) {
	t.Parallel()
	evidence(t, true)
}

// Bazel shows the log of a failed test alone, so this one fails.
func TestShowLog(t *testing.T) {
	t.Error("here to show the log")
}
