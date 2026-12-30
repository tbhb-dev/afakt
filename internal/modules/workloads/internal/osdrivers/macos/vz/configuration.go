// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin && cgo

package vz

import (
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"github.com/Code-Hex/vz/v4"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
)

// configuration describes spec to the framework. Its devices are a VM socket,
// an entropy source and spec's disks.
func configuration(spec workloads.Machine) (*vz.VirtualMachineConfiguration, error) {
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

// console gives config a serial port, which is the guest's hvc0, and copies what
// the guest writes there to to, unless that's nil. end returns once to gets
// nothing anymore. Call it once the VM is off.
//
//coverage:ignore Only a real hypervisor runs a VM.
func console(config *vz.VirtualMachineConfiguration, to io.Writer) (end func(), _ error) {
	if to == nil {
		return func() {}, nil
	}

	output, input, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(err)
	}
	// The attachment has its own descriptor.
	defer func() { _ = input.Close() }()

	attachment, err := vz.NewFileHandleSerialPortAttachment(nil, input)
	if err != nil {
		return nil, errors.Join(err, output.Close())
	}

	serial, err := vz.NewVirtioConsoleDeviceSerialPortConfiguration(attachment)
	if err != nil {
		return nil, errors.Join(err, attachment.Close(), output.Close())
	}

	config.SetSerialPortsVirtualMachineConfiguration(
		[]*vz.VirtioConsoleDeviceSerialPortConfiguration{serial},
	)

	copied := make(chan struct{})

	go func() {
		defer close(copied)

		_, _ = io.Copy(to, output)
	}()

	return sync.OnceFunc(func() {
		_ = attachment.Close()
		// The framework's process can hold the pipe for a moment longer.
		_ = output.SetReadDeadline(time.Now().Add(consoleDrain))
		<-copied
		_ = output.Close()
	}), nil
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

func storage(disk workloads.Disk) (*vz.VirtioBlockDeviceConfiguration, error) {
	// Without a mode, macOS can read past its own cache. On an M1 Mac with macOS 27.2,
	// that damaged the guest's memory while the guest read a disk (tbhb-dev/afakt#1165).
	image, err := vz.NewDiskImageStorageDeviceAttachmentWithCacheAndSync(
		disk.Path,
		disk.ReadOnly,
		vz.DiskImageCachingModeCached,
		vz.DiskImageSynchronizationModeFull,
	)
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
