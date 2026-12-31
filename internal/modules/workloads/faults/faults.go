// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package faults declares the faults of workloads. Each name is the name of the fault's page.
package faults

import "go.tbhb.dev/afakt/internal/modules/faults"

// CredentialDeliveryBreaks is a workload's credentials that don't arrive.
func CredentialDeliveryBreaks() faults.FailureMode {
	return faults.NewFailureMode("credential-delivery-breaks")
}

// CachedImageDamaged is a cached part of an image that doesn't match its digest.
func CachedImageDamaged() faults.FailureMode { return faults.NewFailureMode("cached-image-damaged") }

// ImageDownloadSlow is a download of an image that stopped.
func ImageDownloadSlow() faults.FailureMode { return faults.NewFailureMode("image-download-slow") }

// ImageRegistryUnreachable is a registry of images that doesn't answer.
func ImageRegistryUnreachable() faults.FailureMode {
	return faults.NewFailureMode("image-registry-unreachable")
}

// All returns every fault of workloads.
func All() []faults.FailureMode {
	return []faults.FailureMode{
		CachedImageDamaged(),
		CredentialDeliveryBreaks(),
		ImageDownloadSlow(),
		ImageRegistryUnreachable(),
	}
}
