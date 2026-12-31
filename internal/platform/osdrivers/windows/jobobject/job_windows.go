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
