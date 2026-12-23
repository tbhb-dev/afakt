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
)

const (
	blockDevices = "/sys/block"
	// lunsArgument lists the disks by LUN, from a VMM whose disks have no serial.
	lunsArgument = "afakt.luns="
	// scsiPrefix starts the address of a disk on the VM's one SCSI controller.
	scsiPrefix = "0:0:0:"
)

var errDisk = errors.New("expected one disk")

// printDisk writes the device that holds a disk, such as "work".
func printDisk(disk string) error {
	arguments, err := os.ReadFile("/proc/cmdline")
	if err != nil {
		return fmt.Errorf("find the disk %s: %w", disk, err)
	}

	name, err := findDisk(blockDevices, string(arguments), disk)
	if err == nil {
		_, err = fmt.Println("/dev/" + name)
	}

	return err //nolint:wrapcheck // It names the disk.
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
		return "", fmt.Errorf("find the disk %s: %w", disk, err)
	}

	var found []string

	for _, device := range devices {
		if wanted(filepath.Join(blocks, device.Name())) {
			found = append(found, device.Name())
		}
	}

	if len(found) != 1 {
		return "", fmt.Errorf("find the disk %s: %w, found %d", disk, errDisk, len(found))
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
