// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"syscall"
)

// KillWithParent also ends the proxy on Linux if the supervisor is killed.
func KillWithParent(cmd *exec.Cmd) {
	cmd.SysProcAttr = new(syscall.SysProcAttr)
	cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL
}

func nativeGuestFile(net.Conn) (*os.File, error) {
	return nil, fmt.Errorf("export the guest's socket: %w", os.ErrInvalid)
}
