// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"bytes"
	"fmt"
	"os"
	"strings"
)

// Fields of /proc/PID/stat, counted from the one after the program's name.
const startTime = 19

// Identity tells a process apart from a later one with the same ID. The start
// time counts from the boot, so the identity names the boot too.
func Identity(pid int) (string, error) {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return "", fmt.Errorf("process %d: %w", pid, err)
	}

	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return "", fmt.Errorf("process %d: %w", pid, err)
	}

	// The program's name is in parentheses, and may itself hold any character.
	fields := bytes.Fields(stat[bytes.LastIndexByte(stat, ')')+1:])
	if len(fields) <= startTime {
		return "", fmt.Errorf("process %d: short stat: %w", pid, os.ErrInvalid)
	}

	return fmt.Sprintf("%d %s %s", pid, fields[startTime], strings.TrimSpace(string(boot))), nil
}
