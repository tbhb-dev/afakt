// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package vmimage holds the rules for VM images: the kernel and its system that
// a workload boots. Container images aren't VM images.
package vmimage

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

const (
	prefix      = "sha256:"
	shortLength = 12
)

// Image is one VM image on this machine.
//
//nolint:tagliatelle // The CLI result schema uses snake_case fields.
type Image struct {
	Version      string    `json:"version"` // Empty when nothing records one.
	Digest       string    `json:"digest"`  // The registry manifest's.
	ShortDigest  string    `json:"short_digest"`
	Architecture string    `json:"architecture"`
	Size         int64     `json:"size_bytes"`
	Added        time.Time `json:"added_at"`
	// The workloads that use it, or nil when that can't be known.
	Workloads *int `json:"workloads"`
}

// Inventory is what was found on this machine.
type Inventory struct {
	Images []Image
	// Uses has the image digest of each workload, running or lost. It's empty
	// for a workload whose image can't be known.
	Uses []string
	// Skipped has the reason for each file or folder that couldn't be read.
	Skipped []error
}

// Catalog counts the workloads that use each image, and puts the newest first.
// uses is [Inventory.Uses]. A workload with an unknown image may use any of
// them, so then no count is known.
func Catalog(images []Image, uses []string) []Image {
	count := make(map[string]int)
	for _, digest := range uses {
		count[digest]++
	}

	found := append([]Image{}, images...) // Never nil, so JSON has a list.
	for index := range found {
		image := &found[index]
		hex := strings.TrimPrefix(image.Digest, prefix)
		image.ShortDigest = hex[:min(len(hex), shortLength)]
		image.Workloads = nil

		if count[""] == 0 {
			total := count[image.Digest]
			image.Workloads = &total
		}
	}

	slices.SortFunc(found, func(a, b Image) int {
		return cmp.Or(b.Added.Compare(a.Added), strings.Compare(a.Digest, b.Digest))
	})

	return found
}
