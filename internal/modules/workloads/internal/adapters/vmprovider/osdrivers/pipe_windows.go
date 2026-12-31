// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// Windows has no extra files: a program inherits the handles that its caller names,
// under their values.
func sharePipe(command *exec.Cmd, end *os.File) {
	handle := end.Fd()

	_ = windows.SetHandleInformation(windows.Handle(handle),
		windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT)

	if command.SysProcAttr == nil {
		command.SysProcAttr = new(syscall.SysProcAttr)
	}

	command.SysProcAttr.AdditionalInheritedHandles = append(
		command.SysProcAttr.AdditionalInheritedHandles, syscall.Handle(handle),
	)
}

func pipeNumber(end *os.File) uintptr { return end.Fd() }

func inheritedPipe(number uintptr) *os.File {
	_ = windows.SetHandleInformation(windows.Handle(number), windows.HANDLE_FLAG_INHERIT, 0)

	return os.NewFile(number, "worker")
}
