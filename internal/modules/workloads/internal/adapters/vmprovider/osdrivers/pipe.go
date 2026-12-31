// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers

import (
	"os"
	"os/exec"
)

// SharePipe hands the read end of a pipe to the program that command starts, which
// opens it with [InheritedPipe] and the number of [PipeNumber]. Call it once command
// has the lock of the workload's folder, and no other file yet.
func SharePipe(command *exec.Cmd, end *os.File) { sharePipe(command, end) }

// PipeNumber is how the program that [SharePipe] hands end to finds it.
func PipeNumber(end *os.File) uintptr { return pipeNumber(end) }

// InheritedPipe opens the pipe that the program got from [SharePipe], and keeps it from
// every program that it starts itself.
func InheritedPipe(number uintptr) *os.File { return inheritedPipe(number) }
