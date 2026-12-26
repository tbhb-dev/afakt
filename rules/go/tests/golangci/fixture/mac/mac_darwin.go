// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package mac

import "os"

// Clean removes a file, and ignores the error.
func Clean(name string) {
	os.Remove(name)
}
