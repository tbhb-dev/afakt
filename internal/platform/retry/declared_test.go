// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package retry_test

import "go.tbhb.dev/afakt/internal/modules/faults"

// The tests declare the failure modes that they use, as a module declares its own.
func imageDownloadSlow() faults.FailureMode { return faults.NewFailureMode("image-download-slow") }
func macDiskFull() faults.FailureMode       { return faults.NewFailureMode("mac-disk-full") }
func imageRegistryUnreachable() faults.FailureMode {
	return faults.NewFailureMode("image-registry-unreachable")
}
