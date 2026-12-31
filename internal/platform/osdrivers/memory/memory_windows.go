// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package memory

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var globalMemoryStatusEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// memoryStatus is MEMORYSTATUSEX.
type memoryStatus struct {
	length, load  uint32
	totalPhysical uint64
	_             [6]uint64 // What's free, and the page files and address space.
}

func total() (uint64, error) {
	var status memoryStatus

	status.length = uint32(unsafe.Sizeof(status))

	done, _, err := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status)))
	if done == 0 {
		return 0, fmt.Errorf("GlobalMemoryStatusEx: %w", err)
	}

	return status.totalPhysical, nil
}
