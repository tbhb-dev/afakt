// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hcs

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
)

// The other drivers take the same names.
var diskName = regexp.MustCompile("^[a-z0-9-]{1,14}$")

// checkDisks refuses names that the guest couldn't tell apart, or that would add
// to the kernel's command line.
func checkDisks(disks []workloads.Disk) error {
	taken := map[string]bool{}

	for _, disk := range disks {
		if !diskName.MatchString(disk.Name) || taken[disk.Name] {
			return fmt.Errorf("disk name %q: %w", disk.Name, os.ErrInvalid)
		}

		taken[disk.Name] = true
	}

	return nil
}

// exit reads the service's report about a VM that ended. A VM whose guest shut
// down has stopped, though Destroy comes before the report.
func exit(report string, err error, destroyed bool) workloads.VMExit {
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

	reason := workloads.VMFailed

	switch {
	case ended.Status == 0 && ended.ExitType == "GracefulExit":
		reason = workloads.VMStopped
	case destroyed:
		reason = workloads.VMDestroyed
	}

	return workloads.VMExit{Status: int(ended.Status), Reason: reason}
}
