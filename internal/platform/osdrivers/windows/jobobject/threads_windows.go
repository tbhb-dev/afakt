// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package jobobject

import (
	"errors"
	"fmt"
	"slices"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The errortype analyzer needs these to know how the two error types are used.
var (
	_ error = syscall.Errno(0)
	_ error = windows.NTStatus(0)
)

// Resume lets the threads of a process that started suspended run, and returns how many
// it found. os/exec closes the handle of the first thread, so this finds it in the
// system's list of threads.
func Resume(pid int) (int, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return 0, fmt.Errorf("list the threads: %w", err)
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
			return resumed, err
		}

		resumed++
	}

	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return resumed, fmt.Errorf("list the threads: %w", err)
	}

	return resumed, nil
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

// Thread is SYSTEM_THREAD_INFORMATION, as far as its state and why it waits, from the
// kernel's KTHREAD_STATE and KWAIT_REASON.
type Thread struct {
	_                 [3]int64   // Times.
	_                 uint32     // WaitTime.
	_                 uintptr    // StartAddress.
	_                 [2]uintptr // ClientId.
	_                 [2]int32   // Priorities.
	_                 uint32     // ContextSwitches.
	State, WaitReason uint32
}

// Threads returns the threads of the process, or none if it can't list them.
func Threads(pid int) []Thread {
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
			first := (*Thread)(unsafe.Add(unsafe.Pointer(entry), unsafe.Sizeof(*entry)))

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

// Debugged reports whether a debugger is attached to the process.
func Debugged(pid int) bool {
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
