// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package vmimage holds the rules for VM images: the kernel and its system that
// a workload boots. Container images aren't VM images.
package vmimage

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	prefix      = "sha256:"
	shortLength = 12
)

var (
	errNoImage   = errors.New("no VM image")
	errAmbiguous = errors.New("more than one VM image starts with this digest")
)

// Image is one VM image on this machine.
//
//nolint:tagliatelle // The CLI result schema uses snake_case fields.
type Image struct {
	Version      string    `json:"version"` // Empty when nothing records one.
	Digest       string    `json:"digest"`  // The registry manifest's.
	ShortDigest  string    `json:"short_digest"`
	Architecture string    `json:"architecture"`
	Size         int64     `json:"size_bytes"` // Only what has arrived, if partial.
	Added        time.Time `json:"added_at"`
	Workloads    int       `json:"workloads"` // The workloads that use it.
	Partial      bool      `json:"partial"`   // A download that hasn't finished.
}

// Catalog counts the workloads that use each image, and puts the newest first.
// uses has the image digest of each workload, running or lost.
func Catalog(images []Image, uses []string) []Image {
	count := make(map[string]int)
	for _, digest := range uses {
		count[digest]++
	}

	found := append([]Image{}, images...) // Never nil, so JSON has a list.
	for i := range found {
		hex := strings.TrimPrefix(found[i].Digest, prefix)
		found[i].ShortDigest = hex[:min(len(hex), shortLength)]
		found[i].Workloads = count[found[i].Digest]
	}

	slices.SortFunc(found, func(a, b Image) int {
		return cmp.Or(b.Added.Compare(a.Added), strings.Compare(a.Digest, b.Digest))
	})

	return found
}

// Find returns the one image whose digest starts with ref, which may omit
// "sha256:".
func Find(images []Image, ref string) (Image, error) {
	want := prefix + strings.TrimPrefix(ref, prefix)

	found := slices.DeleteFunc(slices.Clone(images), func(image Image) bool {
		return want == prefix || !strings.HasPrefix(image.Digest, want)
	})

	switch len(found) {
	case 0:
		return Image{}, fmt.Errorf("%w %q", errNoImage, ref)
	case 1:
		return found[0], nil
	default:
		return Image{}, fmt.Errorf("%q: %w", ref, errAmbiguous)
	}
}
