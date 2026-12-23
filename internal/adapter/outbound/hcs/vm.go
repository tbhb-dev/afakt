// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hcs

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// The other drivers take the same names.
var diskName = regexp.MustCompile("^[a-z0-9-]{1,14}$")

// checkDisks refuses names that the guest couldn't tell apart, or that would add
// to the kernel's command line, and files whose names don't end in .vhd.
func checkDisks(disks []workload.Disk) error {
	taken := map[string]bool{}

	for _, disk := range disks {
		if !diskName.MatchString(disk.Name) || taken[disk.Name] {
			return fmt.Errorf("disk name %q: %w", disk.Name, os.ErrInvalid)
		}

		taken[disk.Name] = true

		if !strings.EqualFold(filepath.Ext(disk.Path), ".vhd") {
			return fmt.Errorf("disk %q: %q doesn't end in .vhd: %w",
				disk.Name, disk.Path, os.ErrInvalid)
		}
	}

	return nil
}

// exit reads the service's report about a VM that ended. A VM whose guest shut
// down has stopped, though Destroy comes before the report.
func exit(report string, err error, destroyed bool) workload.VMExit {
	var ended struct {
		Status   int32  `json:"status"`
		ExitType string `json:"exitType"`
	}

	if err == nil {
		err = json.Unmarshal([]byte(report), &ended)
	}

	if err != nil {
		ended.Status = -1
	}

	reason := workload.VMFailed

	switch {
	case ended.Status == 0 && ended.ExitType == "GracefulExit":
		reason = workload.VMStopped
	case destroyed:
		reason = workload.VMDestroyed
	}

	return workload.VMExit{Status: int(ended.Status), Reason: reason}
}
