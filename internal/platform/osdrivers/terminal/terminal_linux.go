// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminal

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// These requests get and set the attributes of a terminal.
const (
	getLines = unix.TCGETS
	setLines = unix.TCSETS
)

// Child status codes from <asm-generic/siginfo.h>; x/sys/unix doesn't export them.
const (
	cldExited  = 1
	cldKilled  = 2
	cldDumped  = 3
	cldStopped = 5
)

// checkChild sends SIGCONT only to a confirmed stopped child.
func checkChild(child *os.Process) (bool, error) {
	if child == nil || child.Pid <= 0 {
		return false, fmt.Errorf("check child: %w", unix.EINVAL)
	}

	var info unix.Siginfo

	var err error

	for {
		err = unix.Waitid(
			unix.P_PID, child.Pid, &info,
			unix.WSTOPPED|unix.WEXITED|unix.WNOWAIT|unix.WNOHANG, nil,
		)
		if !errors.Is(err, unix.EINTR) {
			break
		}
	}

	if err != nil {
		return false, fmt.Errorf("waitid child %d: %w", child.Pid, err)
	}

	if info.Signo == 0 {
		return false, nil
	}

	switch info.Code {
	case cldExited, cldKilled, cldDumped:
		return true, nil
	case cldStopped:
		return continueChild(child)
	}

	return false, nil
}

func continueChild(child *os.Process) (bool, error) {
	err := child.Signal(unix.SIGCONT)
	if errors.Is(err, os.ErrProcessDone) {
		return true, nil
	}

	if err != nil {
		return false, fmt.Errorf("continue child %d: %w", child.Pid, err)
	}

	return false, nil
}
