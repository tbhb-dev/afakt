// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package memory

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// status is Windows' MEMORYSTATUSEX.
type status struct {
	length, load                                                             uint32
	physical, free, pageFile, freePageFile, virtual, freeVirtual, extendedVM uint64
}

func total() (uint64, error) {
	var memory status

	memory.length = uint32(unsafe.Sizeof(memory)) //nolint:gosec // The function takes the size.
	read := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

	//nolint:gosec // The function takes a pointer to the structure.
	done, _, err := read.Call(uintptr(unsafe.Pointer(&memory)))
	if done == 0 {
		return 0, fmt.Errorf("GlobalMemoryStatusEx: %w", err)
	}

	return memory.physical, nil
}
