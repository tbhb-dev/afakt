// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package faults declares the faults of workloads. Each name is the name of the fault's page.
package faults

import "go.tbhb.dev/afakt/internal/platform/faults"

// CachedImageDamaged is a cached part of an image that doesn't match its digest.
func CachedImageDamaged() faults.Fault { return faults.Declare("cached-image-damaged") }

// ImageDownloadSlow is a download of an image that stopped.
func ImageDownloadSlow() faults.Fault { return faults.Declare("image-download-slow") }

// ImageRegistryUnreachable is a registry of images that doesn't answer.
func ImageRegistryUnreachable() faults.Fault { return faults.Declare("image-registry-unreachable") }

// All returns every fault of workloads.
func All() []faults.Fault {
	return []faults.Fault{CachedImageDamaged(), ImageDownloadSlow(), ImageRegistryUnreachable()}
}
