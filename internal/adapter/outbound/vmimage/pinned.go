// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage

import (
	"errors"
	"fmt"
	"strings"

	_ "embed"
)

//go:embed images.txt
var pinned string

//go:embed hyperv/images.txt
var pinnedHyperV string

// Pinned returns the reference, with its digest, of the one VM image that this
// build of afakt pins for target: amd64, arm64 or hyperv-amd64.
func Pinned(target string) (string, error) {
	// Hyper-V's pin comes first, so TestPinned fails if amd64 ever matches it.
	for line := range strings.Lines(pinnedHyperV + "\n" + pinned) {
		reference := strings.TrimSpace(line)

		name, digest, _ := strings.Cut(reference, "@")
		if strings.HasSuffix(name, "/afakt-vm-base-"+target) && validDigest.MatchString(digest) {
			return reference, nil
		}
	}

	return "", fmt.Errorf("afakt has no VM image for %s: %w", target, errors.ErrUnsupported)
}
