// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const groups = true

// The errortype analyzer needs this to know how windows.NTStatus is used.
var _ error = windows.NTStatus(0)

// A command that group prepared starts suspended, and start puts it in a job before it
// runs. A command that only detach prepared gets no job.
const suspended = windows.CREATE_SUSPENDED

// held is what this process keeps of a command that start put in a job.
type held struct {
	// job ends what's in it when its last handle closes, so also when this process ends,
	// however it ends.
	job windows.Handle
	// command keeps Windows from giving the command's ID to another process.
	command windows.Handle
}

var jobs = struct {
	sync.Mutex

	byID map[int]held
}{byID: map[int]held{}}

func detach(command *exec.Cmd) {
	attributes(command).CreationFlags |= windows.DETACHED_PROCESS |
		windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_BREAKAWAY_FROM_JOB
}

// Windows can't ask a process that has no console.
func terminate(target *os.Process) error {
	err := target.Kill()
	if err != nil {
		return fmt.Errorf("end process %d: %w", target.Pid, err)
	}

	return nil
}

func group(command *exec.Cmd) {
	attributes(command).CreationFlags |= suspended
	// The job stays, so that KillGroup after Wait still finds it by the ID.
	command.Cancel = func() error { return endJob(command.Process.Pid, false) }
}

func start(command *exec.Cmd) error {
	if command.SysProcAttr == nil || command.SysProcAttr.CreationFlags&suspended == 0 {
		return errors.Join(command.Start())
	}

	// The command ends with this process, so it has no reason to leave this process's
	// jobs, and a job that forbids that would make the start fail.
	command.SysProcAttr.CreationFlags &^= windows.CREATE_BREAKAWAY_FROM_JOB

	job, err := newJob()
	if err != nil {
		return fmt.Errorf("make a job for %s: %w", command.Path, err)
	}

	return startIn(job, command)
}

// startIn starts command, which is suspended, in job, and takes the job over. If it
// can't, the command never runs.
func startIn(job windows.Handle, command *exec.Cmd) error {
	started, err := enter(job, command)
	if err == nil {
		return nil
	}

	_ = windows.CloseHandle(job)

	if started {
		// Outside the lock: Wait waits for a cancel, which waits for the lock.
		_ = command.Process.Kill()
		_ = command.Wait()
	}

	return fmt.Errorf("start %s in a job: %w", command.Path, err)
}

func newJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil) // No child inherits this handle.
	if err != nil {
		return 0, fmt.Errorf("create: %w", err)
	}

	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION

	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE

	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err != nil {
		_ = windows.CloseHandle(job)

		return 0, fmt.Errorf("end with the last handle: %w", err)
	}

	return job, nil
}

// enter starts command, which is suspended, puts it in job, and lets it run. It reports
// whether the process exists. A cancel that comes in between waits for the lock.
func enter(job windows.Handle, command *exec.Cmd) (bool, error) {
	jobs.Lock()
	defer jobs.Unlock()

	err := command.Start()
	if err != nil {
		return false, errors.Join(err)
	}

	var kept windows.Handle

	withErr := command.Process.WithHandle(func(process uintptr) {
		err = windows.AssignProcessToJobObject(job, windows.Handle(process))
		if err == nil {
			self := windows.CurrentProcess()
			err = windows.DuplicateHandle(self, windows.Handle(process), self, &kept,
				0, false, windows.DUPLICATE_SAME_ACCESS)
		}
	})

	err = errors.Join(withErr, err)
	if err == nil {
		err = resume(command.Process.Pid)
	}

	if err != nil {
		if kept != 0 {
			_ = windows.CloseHandle(kept)
		}

		return true, err
	}

	jobs.byID[command.Process.Pid] = held{job: job, command: kept}

	return true, nil
}

// resume lets the threads of a process that started suspended run. os/exec closes the
// handle of the first thread, so this finds it in the system's list of threads.
func resume(pid int) error {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return fmt.Errorf("list the threads: %w", err)
	}

	defer func() { _ = windows.CloseHandle(snapshot) }()

	var entry windows.ThreadEntry32

	entry.Size = uint32(unsafe.Sizeof(entry))
	resumed := 0

	for err = windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID != uint32(pid) {
			continue
		}

		err = resumeThread(entry.ThreadID)
		if err != nil {
			return err
		}

		resumed++
	}

	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return fmt.Errorf("list the threads: %w", err)
	}

	if resumed == 0 {
		return fmt.Errorf("process %d has no thread to resume: %w", pid, ErrGone)
	}

	return nil
}

func resumeThread(id uint32) error {
	thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, id)
	if err != nil {
		return fmt.Errorf("open thread %d: %w", id, err)
	}

	defer func() { _ = windows.CloseHandle(thread) }()

	_, err = windows.ResumeThread(thread)
	if err != nil {
		return fmt.Errorf("resume thread %d: %w", id, err)
	}

	return nil
}

func killGroup(pid int) error { return endJob(pid, true) }

// endJob ends everything in the job of the command with the ID, and with release, closes
// the job. Without a job here, it ends the one process.
func endJob(pid int, release bool) error {
	jobs.Lock()
	defer jobs.Unlock()

	found, ok := jobs.byID[pid]
	if !ok {
		return killOne(pid)
	}

	err := windows.TerminateJobObject(found.job, 1)

	if release {
		// Closing the last handle of the job ends what's in it, too.
		err = windows.CloseHandle(found.job)
		_ = windows.CloseHandle(found.command)

		delete(jobs.byID, pid)
	}

	if err != nil {
		return fmt.Errorf("end the job of process %d: %w", pid, err)
	}

	return nil
}

// killOne ends the process with the ID, if it runs. What it started runs on: Windows
// reuses IDs, so the ID of a parent doesn't say who started a process.
func killOne(pid int) error {
	handle, err := windows.OpenProcess(
		windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE,
		false, uint32(pid),
	)
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("open process %d: %w", pid, err)
	}

	defer func() { _ = windows.CloseHandle(handle) }()

	// Windows ignores the low bits of an ID, so it can open a neighbor of one that no
	// process has.
	opened, err := windows.GetProcessId(handle)
	if err != nil {
		return fmt.Errorf("check process %d: %w", pid, err)
	}

	if opened != uint32(pid) {
		return nil
	}

	err = windows.TerminateProcess(handle, 1)
	if err == nil {
		return nil
	}

	// Windows refuses to end a process that has ended.
	event, waitErr := windows.WaitForSingleObject(handle, 0)
	if waitErr == nil && event == windows.WAIT_OBJECT_0 {
		return nil
	}

	return fmt.Errorf("end process %d: %w", pid, err)
}

func attributes(command *exec.Cmd) *syscall.SysProcAttr {
	if command.SysProcAttr == nil {
		command.SysProcAttr = new(syscall.SysProcAttr)
	}

	return command.SysProcAttr
}

// The states of a thread, and the reasons that it waits, from the kernel's KTHREAD_STATE
// and KWAIT_REASON.
const (
	waiting       = 5
	executive     = 0  // The kernel waits for something, as for a debugger's answer.
	waitSuspended = 5  // Somebody suspended the thread.
	waitWrSuspend = 12 // The same, as the kernel names it elsewhere.
)

// thread is SYSTEM_THREAD_INFORMATION, as far as its state and why it waits.
type thread struct {
	_                 [3]int64   // Times.
	_                 uint32     // WaitTime.
	_                 uintptr    // StartAddress.
	_                 [2]uintptr // ClientId.
	_                 [2]int32   // Priorities.
	_                 uint32     // ContextSwitches.
	state, waitReason uint32
}

func paused(_ context.Context, pid int) bool {
	stopped, others := 0, 0

	for _, each := range threads(pid) {
		switch {
		case each.state != waiting:
			return false
		case each.waitReason == waitSuspended || each.waitReason == waitWrSuspend:
			stopped++
		case each.waitReason == executive:
			others++
		default:
			return false
		}
	}

	// The thread that told a debugger of the stop isn't suspended. It waits in the kernel
	// for the debugger's answer.
	return stopped > 0 && (others == 0 || others == 1 && debugged(pid))
}

// threads returns the threads of the process, or none if it can't list them.
func threads(pid int) []thread {
	// In units of 8 bytes, so that the entries are aligned.
	buffer := make([]uint64, 1<<16)

	for {
		var length uint32

		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation,
			unsafe.Pointer(&buffer[0]), uint32(len(buffer)*8), &length)
		if err == nil {
			break
		}

		if !errors.Is(err, windows.STATUS_INFO_LENGTH_MISMATCH) {
			return nil
		}

		// Processes can start before the next try.
		buffer = make([]uint64, max(int(length/8), len(buffer))+1<<12)
	}

	for offset := uintptr(0); ; {
		entry := (*windows.SYSTEM_PROCESS_INFORMATION)(
			unsafe.Add(unsafe.Pointer(&buffer[0]), offset),
		)
		if entry.UniqueProcessID == uintptr(pid) {
			// The threads follow their process's entry.
			first := (*thread)(unsafe.Add(unsafe.Pointer(entry), unsafe.Sizeof(*entry)))

			return slices.Clone(unsafe.Slice(first, entry.NumberOfThreads))
		}

		if entry.NextEntryOffset == 0 {
			return nil
		}

		offset += uintptr(entry.NextEntryOffset)
	}
}

var checkRemoteDebuggerPresent = windows.NewLazySystemDLL("kernel32.dll").
	NewProc("CheckRemoteDebuggerPresent")

func debugged(pid int) bool {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}

	defer func() { _ = windows.CloseHandle(handle) }()

	var present int32

	done, _, _ := checkRemoteDebuggerPresent.Call(
		uintptr(handle),
		uintptr(unsafe.Pointer(&present)),
	)

	return done != 0 && present != 0
}
