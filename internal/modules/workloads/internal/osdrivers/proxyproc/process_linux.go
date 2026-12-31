// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc

import (
	"os/exec"
	"syscall"
)

// KillWithParent also ends the proxy on Linux if the supervisor is killed.
func KillWithParent(cmd *exec.Cmd) {
	cmd.SysProcAttr = new(syscall.SysProcAttr)
	cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL
}
