// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package filestest

import "io/fs"

// HasMode reports true: Windows says who may use a file in its access list, which the
// mode doesn't show.
func HasMode(fs.FileInfo, fs.FileMode) bool { return true }
