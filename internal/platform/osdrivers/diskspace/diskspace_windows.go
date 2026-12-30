// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package diskspace

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func free(folder string) (uint64, error) {
	name, err := windows.UTF16PtrFromString(folder)
	if err != nil {
		return 0, fmt.Errorf("folder %q: %w", folder, err)
	}

	var available uint64

	err = windows.GetDiskFreeSpaceEx(name, &available, nil, nil)
	if err != nil {
		return 0, fmt.Errorf("GetDiskFreeSpaceEx %q: %w", folder, err)
	}

	return available, nil
}
