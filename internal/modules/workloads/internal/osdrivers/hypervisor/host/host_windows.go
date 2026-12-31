// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the hypervisor driver of the system that a program is built for.
package host

import (
	"errors"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/hypervisor"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/windows/hcs"
	"go.tbhb.dev/afakt/internal/platform/capture"
)

const (
	consoleName  = "console"
	consoleLimit = 1 << 20
	privateFile  = 0o600
)

// New returns this system's driver. The guest's console goes to a file in dir,
// which keeps its first consoleLimit bytes.
//
//nolint:ireturn // Callers must not see which system's driver they have.
func New(_, dir string) hypervisor.Driver {
	to := &console{path: filepath.Join(dir, consoleName), begun: false}

	return hcs.Driver{Console: capture.Limit(to, consoleLimit)}
}

// Commands returns the modes that afakt-workload offers on Windows.
func Commands() map[string]hypervisor.Command { return nil }

// IsolationLevel is the Hyper-V group's: without afakt's VM service, the worker's
// account controls every virtual machine on its computer.
func IsolationLevel() string { return workloads.HyperVGroup }

// console appends to the file at path. It keeps no handle, so Windows can delete
// the folder once the VM is gone.
type console struct {
	path  string
	begun bool // The first write replaced what an earlier VM left.
}

func (c *console) Write(data []byte) (int, error) {
	if !c.begun {
		err := os.WriteFile(c.path, nil, privateFile)
		if err != nil {
			return 0, err //nolint:wrapcheck // It names the path, and capture adds "write".
		}

		c.begun = true
	}

	file, err := os.OpenFile(c.path, os.O_WRONLY|os.O_APPEND, privateFile)
	if err != nil {
		return 0, err //nolint:wrapcheck // It names the path, and capture adds "write".
	}

	written, err := file.Write(data)

	return written, errors.Join(err, file.Close())
}
