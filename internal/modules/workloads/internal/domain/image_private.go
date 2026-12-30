// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"strings"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// PrivateReference returns the tag or the digest of a normalized reference to
// workloads.PrivateImage, and whether it's one. If it has both, the digest counts. From there
// on, use workloads.PrivateImage and not the host as somebody wrote it.
func PrivateReference(image string) (string, bool) {
	registry, repository, _ := strings.Cut(workloads.PrivateImage, "/")
	host, rest, _ := strings.Cut(image, "/")
	rest, digest, pinned := strings.Cut(rest, "@")
	name, tag, tagged := strings.Cut(rest, ":")

	// Normalizing keeps a port that says no more than https does.
	if !strings.EqualFold(strings.TrimSuffix(host, ":443"), registry) || name != repository {
		return "", false
	}

	if pinned {
		return digest, true
	}

	return tag, tagged
}
