// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin && cgo

package vz

import (
	"errors"
	"os"

	"github.com/Code-Hex/vz/v4"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// configuration describes spec to the framework. Its devices are a VM socket,
// an entropy source and spec's disks.
func configuration(spec workload.Machine) (*vz.VirtualMachineConfiguration, error) {
	if spec.VCPUs < 1 || spec.MemoryBytes < 1 {
		return nil, os.ErrInvalid
	}

	loader, err := vz.NewLinuxBootLoader(spec.Kernel,
		vz.WithInitrd(spec.Initrd), vz.WithCommandLine("console=hvc0 "+spec.CommandLine))
	if err != nil {
		return nil, errors.Join(err)
	}

	config, err := vz.NewVirtualMachineConfiguration(
		loader, uint(spec.VCPUs), uint64(spec.MemoryBytes),
	)
	if err != nil {
		return nil, errors.Join(err)
	}

	err = attachDevices(config)
	if err != nil {
		return nil, err
	}

	disks := make([]vz.StorageDeviceConfiguration, 0, len(spec.Disks))

	for _, disk := range spec.Disks {
		device, err := storage(disk)
		if err != nil {
			return nil, err
		}

		disks = append(disks, device)
	}

	config.SetStorageDevicesVirtualMachineConfiguration(disks)

	_, err = config.Validate()

	return config, errors.Join(err)
}

func attachDevices(config *vz.VirtualMachineConfiguration) error {
	sock, err := vz.NewVirtioSocketDeviceConfiguration()
	if err != nil {
		return errors.Join(err)
	}

	entropy, err := vz.NewVirtioEntropyDeviceConfiguration()
	if err != nil {
		return errors.Join(err)
	}

	config.SetSocketDevicesVirtualMachineConfiguration([]vz.SocketDeviceConfiguration{sock})
	config.SetEntropyDevicesVirtualMachineConfiguration(
		[]*vz.VirtioEntropyDeviceConfiguration{entropy},
	)

	return nil
}

func storage(disk workload.Disk) (*vz.VirtioBlockDeviceConfiguration, error) {
	image, err := vz.NewDiskImageStorageDeviceAttachment(disk.Path, disk.ReadOnly)
	if err != nil {
		return nil, errors.Join(err)
	}

	device, err := vz.NewVirtioBlockDeviceConfiguration(image)
	if err != nil {
		return nil, errors.Join(err)
	}

	err = device.SetBlockDeviceIdentifier("afakt-" + disk.Name)

	return device, errors.Join(err)
}
