// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package hcs

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	mebibyte  = 1 << 20
	bootFiles = 2 // The kernel and the initrd.

	// LinuxKernelDirect is new in schema 2.2, which Windows has from version
	// 1903, build 18362:
	// https://learn.microsoft.com/en-us/virtualization/api/hcs/schemareference#schema-version-map
	schemaMajor = 2
	schemaMinor = 2
)

type object = map[string]any

// document describes the VM to the compute service. Only account may reach the
// guest's sockets, and the VM ends when the last handle to it closes.
func document(machine workload.Machine, pipe, account string) (string, error) {
	err := checkNames(machine.Disks)
	if err != nil {
		return "", err
	}

	attachments := object{}
	luns := make([]string, 0, len(machine.Disks))

	for lun, disk := range machine.Disks {
		attachments[strconv.Itoa(lun)] = object{
			"Type": "VirtualDisk", "Path": disk.Path, "ReadOnly": disk.ReadOnly,
		}

		luns = append(luns, disk.Name)
	}

	// Hyper-V disks have no serial, so the guest gets their order instead.
	args := "console=ttyS0 afakt.luns=" + strings.Join(luns, ",") + " " + machine.CommandLine
	access := "D:P(A;;FA;;;" + account + ")"

	text, err := json.Marshal(object{
		"SchemaVersion":                     object{"Major": schemaMajor, "Minor": schemaMinor},
		"Owner":                             "afakt",
		"ShouldTerminateOnLastHandleClosed": true,
		"VirtualMachine": object{
			"StopOnReset": true,
			"Chipset": object{"LinuxKernelDirect": object{
				"KernelFilePath": machine.Kernel,
				"InitRdPath":     machine.Initrd,
				"KernelCmdLine":  args,
			}},
			"ComputeTopology": object{
				"Memory": object{
					"SizeInMB": machine.MemoryBytes / mebibyte, "AllowOvercommit": true,
				},
				"Processor": object{"Count": machine.VCPUs},
			},
			"Devices": object{
				"Scsi":     object{"0": object{"Attachments": attachments}},
				"ComPorts": object{"0": object{"NamedPipe": pipe}},
				"HvSocket": object{"HvSocketConfig": object{
					"DefaultBindSecurityDescriptor":    access,
					"DefaultConnectSecurityDescriptor": access,
				}},
			},
		},
	})

	return string(text), err
}

// absolute makes the paths fit for the compute service, which has its own folder.
func absolute(machine workload.Machine) (workload.Machine, error) {
	disks := make([]workload.Disk, len(machine.Disks))
	copy(disks, machine.Disks)
	machine.Disks = disks

	paths := make([]*string, 0, len(disks)+bootFiles)
	paths = append(paths, &machine.Kernel, &machine.Initrd)

	for lun := range disks {
		paths = append(paths, &disks[lun].Path)
	}

	for _, path := range paths {
		full, err := filepath.Abs(*path)
		if err != nil {
			return machine, err //nolint:wrapcheck // It names the path.
		}

		*path = full
	}

	return machine, nil
}
