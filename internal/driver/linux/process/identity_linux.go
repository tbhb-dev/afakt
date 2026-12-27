// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"

	"go.tbhb.dev/afakt/internal/driver/process"
)

// Fields of /proc/PID/stat, counted from the one after the program's name.
const state, threads, startTime = 0, 17, 19

// Identity tells a running process apart from a later one with the same ID.
// The start time counts from the boot, so the identity names the boot too.
func (System) Identity(pid int) (string, error) {
	// Read this first: without /proc it fails, rather than every process
	// looking gone.
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return "", fmt.Errorf("process %d: %w", pid, err)
	}

	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		// /proc can hide another user's process, so ask the kernel too.
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			err = process.ErrGone
		}

		return "", fmt.Errorf("process %d: %w", pid, err)
	}

	// The program's name is in parentheses, and may itself hold any character.
	fields := bytes.Fields(stat[bytes.LastIndexByte(stat, ')')+1:])
	if len(fields) <= startTime {
		return "", fmt.Errorf("process %d: short stat: %w", pid, os.ErrInvalid)
	}

	// An ended process keeps its file until its parent collects it. A zombie
	// with other threads is still running them.
	if s := string(fields[state]); s == "X" || s == "Z" && string(fields[threads]) == "1" {
		return "", fmt.Errorf("process %d: %w", pid, process.ErrGone)
	}

	return fmt.Sprintf("%d %s %s", pid, fields[startTime], strings.TrimSpace(string(boot))), nil
}
