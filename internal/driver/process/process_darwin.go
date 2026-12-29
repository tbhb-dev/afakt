// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"slices"

	"golang.org/x/sys/unix"
)

// allEnded reports whether no process of the group still runs. macOS refuses a signal to
// such a group until somebody has collected its processes.
func allEnded(group int) bool {
	members, err := unix.SysctlKinfoProcSlice("kern.proc.pgrp", group)

	return err == nil && !slices.ContainsFunc(members, func(member unix.KinfoProc) bool {
		return member.Proc.P_stat != zombie && member.Proc.P_flag&exiting == 0
	})
}
