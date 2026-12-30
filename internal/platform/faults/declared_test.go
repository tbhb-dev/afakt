// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults_test

import "go.tbhb.dev/afakt/internal/platform/faults"

// The tests declare the faults that they use, as a module declares its own.
//
//nolint:gochecknoglobals // A module declares its faults the same way.
var (
	cachedImageDamaged       = faults.Declare("cached-image-damaged")
	imageDownloadSlow        = faults.Declare("image-download-slow")
	imageRegistryUnreachable = faults.Declare("image-registry-unreachable")
	macDiskFull              = faults.Declare("mac-disk-full")
)
