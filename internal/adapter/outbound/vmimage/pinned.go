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

// Pinned returns the reference, with its digest, of the one VM image that this
// build of afakt boots on arch.
func Pinned(arch string) (string, error) {
	for line := range strings.Lines(pinned) {
		reference := strings.TrimSpace(line)

		name, digest, _ := strings.Cut(reference, "@")
		if strings.HasSuffix(name, "/afakt-vm-base-"+arch) && validDigest.MatchString(digest) {
			return reference, nil
		}
	}

	return "", fmt.Errorf("afakt has no VM image for %s: %w", arch, errors.ErrUnsupported)
}
