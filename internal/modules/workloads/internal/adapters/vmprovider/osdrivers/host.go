// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package osdrivers has what this host system does in its own way for the VM
// provider: whether it can run workloads from the server, and how a supervisor
// starts.
package osdrivers

import (
	"os"
	"os/exec"
)

// CheckWorkloads returns the reason why this system can't run workloads, or nil.
func CheckWorkloads() error { return checkWorkloads() }

// ShareLife passes life, the pipe that ends with a worker, to command. Call it
// before the start, and after what else command inherits in order.
func ShareLife(command *exec.Cmd, life *os.File) { shareLife(command, life) }

// Life returns the pipe that [ShareLife] passed to this program.
func Life() *os.File { return life() }

// StartError says what a refused start of a detached program means, where the
// system's own words don't. It returns nil for nil.
func StartError(err error) error { return startError(err) }
