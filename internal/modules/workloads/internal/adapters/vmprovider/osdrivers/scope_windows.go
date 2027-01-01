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

// LeaveService leaves command as it is, because a detached program breaks away from
// the job object of its parent. It fails with [workloads.ErrNoBreakaway] if the job of
// this program allows no such start.
func LeaveService(context.Context, *exec.Cmd, string) error {
	var member int32

	// x/sys doesn't have this one.
	answered, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob").
		Call(uintptr(windows.CurrentProcess()), 0, uintptr(unsafe.Pointer(&member)))
	if answered == 0 {
		return fmt.Errorf("ask whether a job runs this program: %w", err)
	}

	if member == 0 {
		return nil
	}

	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION

	// Without a handle, this reads the job that a start has to leave.
	err = windows.QueryInformationJobObject(0, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)), nil)
	if err != nil {
		return fmt.Errorf("read the job of this program: %w", err)
	}

	const leaves = windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK |
		windows.JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK
	if limits.BasicLimitInformation.LimitFlags&leaves == 0 {
		return workloads.ErrNoBreakaway
	}

	return nil
}
