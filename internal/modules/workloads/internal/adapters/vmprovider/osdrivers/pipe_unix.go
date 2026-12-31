// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package osdrivers

import (
	"os"
	"os/exec"
	"syscall"
)

// The descriptor of the first file after the lock of the workload's folder.
const pipeDescriptor = 4

func sharePipe(command *exec.Cmd, end *os.File) {
	command.ExtraFiles = append(command.ExtraFiles, end)
}

func pipeNumber(*os.File) uintptr { return pipeDescriptor }

func inheritedPipe(number uintptr) *os.File {
	syscall.CloseOnExec(int(number))

	return os.NewFile(number, "worker")
}
