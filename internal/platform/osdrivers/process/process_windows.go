// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/jobobject/host"
)

const groups = host.Supported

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

// Ctrl-Break reaches only a process group on the sender's console.
func interruptible(command *exec.Cmd) {
	// x/sys doesn't have this one. It fails when this program has a console already,
	// which is what the child needs.
	_, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("AllocConsole").Call()

	if command.SysProcAttr == nil {
		command.SysProcAttr = new(syscall.SysProcAttr)
	}

	command.SysProcAttr.CreationFlags |= windows.CREATE_NEW_PROCESS_GROUP
}

func interrupt(target *os.Process) error {
	err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(target.Pid))
	if err != nil {
		return fmt.Errorf("interrupt process %d: %w", target.Pid, err)
	}

	return nil
}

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

	job, err := host.New()
	if err != nil {
		return fmt.Errorf("make a job for %s: %w", command.Path, err)
	}

	return startIn(windows.Handle(job), command)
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

// resume lets the threads of a process that started suspended run.
func resume(pid int) error {
	resumed, err := host.Resume(pid)
	if err != nil {
		return fmt.Errorf("resume process %d: %w", pid, err)
	}

	if resumed == 0 {
		return fmt.Errorf("process %d has no thread to resume: %w", pid, ErrGone)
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

func paused(_ context.Context, pid int) bool {
	stopped, others := 0, 0

	for _, each := range host.Threads(pid) {
		switch {
		case each.State != waiting:
			return false
		case each.WaitReason == waitSuspended || each.WaitReason == waitWrSuspend:
			stopped++
		case each.WaitReason == executive:
			others++
		default:
			return false
		}
	}

	// The thread that told a debugger of the stop isn't suspended. It waits in the kernel
	// for the debugger's answer.
	return stopped > 0 && (others == 0 || others == 1 && host.Debugged(pid))
}

// Self returns this process's token.
func Self() windows.Token { return windows.GetCurrentProcessToken() }
