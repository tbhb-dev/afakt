// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc

import "os/exec"

// KillWithParent is handled on macOS by the proxy's control socket.
func KillWithParent(*exec.Cmd) {}
