// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package tagged

import "os"

// Tagged is left to Windows by its build line.
func Tagged() {
	os.Remove("tagged")
}
