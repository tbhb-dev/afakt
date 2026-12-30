// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package pid1

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	blockDevices = "/sys/block"
	deviceNodes  = "/dev"
	// lunsArgument lists the disks by LUN, from a VMM whose disks have no serial.
	lunsArgument = "afakt.luns="
	// scsiPrefix starts the address of a disk on the VM's one SCSI controller.
	scsiPrefix = "0:0:0:"

	diskLimit = 2 * time.Second
	diskPause = 5 * time.Millisecond
)

var errDisk = errors.New("expected one disk")

// printDisk writes the device that holds a disk, such as "work".
func printDisk(disk string) error {
	device, err := DeviceOf(disk)
	if err == nil {
		_, err = fmt.Println(device)
	}

	return err
}

// DeviceOf returns the device node that holds a disk, such as "work".
func DeviceOf(disk string) (string, error) {
	arguments, err := os.ReadFile("/proc/cmdline")
	if err != nil {
		return "", fmt.Errorf("find the disk %s: %w", disk, err)
	}

	return waitForDisk(blockDevices, deviceNodes, string(arguments), disk)
}

// waitForDisk returns the device node of a disk. Linux can start the guest before
// it has found every disk, so it looks again for one that's missing.
func waitForDisk(blocks, nodes, arguments, disk string) (string, error) {
	// ast-grep-ignore: fault-handling-003 -- It only waits for Linux to find the disk.
	for deadline := time.Now().Add(diskLimit); ; time.Sleep(diskPause) {
		name, err := findDisk(blocks, arguments, disk)
		node := filepath.Join(nodes, name)

		if err == nil {
			_, err = os.Stat(node)
		}

		if err == nil {
			return node, nil
		}

		if time.Now().After(deadline) {
			return "", fmt.Errorf("find the disk %s: %w", disk, err)
		}
	}
}

func findDisk(blocks, arguments, disk string) (string, error) {
	wanted := func(device string) bool { return hasSerial(device, "afakt-"+disk) }

	for argument := range strings.FieldsSeq(arguments) {
		luns, ok := strings.CutPrefix(argument, lunsArgument)
		if ok {
			lun := slices.Index(strings.Split(luns, ","), disk)
			wanted = func(device string) bool { return hasLUN(device, lun) }
		}
	}

	devices, err := os.ReadDir(blocks)
	if err != nil {
		return "", fmt.Errorf("list the disks: %w", err)
	}

	var found []string

	for _, device := range devices {
		if wanted(filepath.Join(blocks, device.Name())) {
			found = append(found, device.Name())
		}
	}

	if len(found) != 1 {
		return "", fmt.Errorf("%w, found %d", errDisk, len(found))
	}

	return found[0], nil
}

func hasSerial(device, serial string) bool {
	for _, name := range []string{"serial", "device/serial"} {
		data, err := os.ReadFile(filepath.Join(device, name)) //nolint:gosec // Below /sys.
		if err == nil && string(bytes.TrimSpace(data)) == serial {
			return true
		}
	}

	return false
}

func hasLUN(device string, lun int) bool {
	address, err := os.Readlink(filepath.Join(device, "device"))

	return err == nil && filepath.Base(address) == scsiPrefix+strconv.Itoa(lun)
}
