// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers

import (
	"context"
	"fmt"
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// x/sys/windows does not expose IsProcessInJob.
var isProcessInJob = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")

// LeaveService checks whether a detached command can leave this process's job.
// It returns [workloads.ErrNoBreakaway] if the job forbids breakaway.
func LeaveService(context.Context, *exec.Cmd, string) error {
	var member int32

	answered, _, err := isProcessInJob.Call(
		uintptr(windows.CurrentProcess()),
		0,
		uintptr(unsafe.Pointer(&member)),
	)
	if answered == 0 {
		return fmt.Errorf("check Windows job membership: %w", err)
	}

	if member == 0 {
		return nil
	}

	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION

	// Without a handle, Windows queries the process's immediate job.
	err = windows.QueryInformationJobObject(0, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)), nil)
	if err != nil {
		return fmt.Errorf("read Windows job limits: %w", err)
	}

	const breakaway = windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK |
		windows.JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK
	if limits.BasicLimitInformation.LimitFlags&breakaway == 0 {
		return workloads.ErrNoBreakaway
	}

	return nil
}
