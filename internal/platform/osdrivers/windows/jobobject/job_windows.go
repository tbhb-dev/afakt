// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package jobobject makes the calls about Windows's job objects, and about what runs in
// them, that need a pointer to a struct.
package jobobject

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// New makes a job that ends what's in it when its last handle closes. The caller closes
// the handle, and no child inherits it.
func New() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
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

// x/sys/windows does not expose IsProcessInJob.
var isProcessInJob = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")

// CurrentAllowsBreakaway reports whether this process has no job or its immediate
// job allows explicit or silent breakaway.
func CurrentAllowsBreakaway() (bool, error) {
	var member int32

	answered, _, err := isProcessInJob.Call(
		uintptr(windows.CurrentProcess()),
		0,
		uintptr(unsafe.Pointer(&member)),
	)
	if answered == 0 {
		return false, fmt.Errorf("check Windows job membership: %w", err)
	}

	if member == 0 {
		return true, nil
	}

	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION

	// Without a handle, Windows queries the process's immediate job.
	err = windows.QueryInformationJobObject(0, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)), nil)
	if err != nil {
		return false, fmt.Errorf("read Windows job limits: %w", err)
	}

	const breakaway = windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK |
		windows.JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK

	return limits.BasicLimitInformation.LimitFlags&breakaway != 0, nil
}
