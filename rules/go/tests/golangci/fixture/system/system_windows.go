// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package system

import "os"

// Named is left to Windows by the name of its file.
func Named() {
	os.Remove("named")
}
