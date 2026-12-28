// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import "strings"

// PrivateImage is afakt's image with the agents. Only the server can sign in for it.
const PrivateImage = "ghcr.io/tbhb-dev/afakt-workload-agents"

// PrivateReference returns the tag or the digest of a normalized reference to
// PrivateImage, and whether it's one. If it has both, the digest counts. From there
// on, use PrivateImage and not the host as somebody wrote it.
func PrivateReference(image string) (string, bool) {
	registry, repository, _ := strings.Cut(PrivateImage, "/")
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
