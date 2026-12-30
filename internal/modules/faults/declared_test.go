// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults_test

import "go.tbhb.dev/afakt/internal/modules/faults"

// The tests declare the failure modes that they use, as a module declares its own.
func cachedImageDamaged() faults.FailureMode { return faults.NewFailureMode("cached-image-damaged") }
func imageDownloadSlow() faults.FailureMode  { return faults.NewFailureMode("image-download-slow") }
func imageRegistryUnreachable() faults.FailureMode {
	return faults.NewFailureMode("image-registry-unreachable")
}
func macDiskFull() faults.FailureMode { return faults.NewFailureMode("mac-disk-full") }
