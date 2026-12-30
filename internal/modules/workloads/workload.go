// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"strings"
)

// CommitFormat returns the format of a commit's whole ID in lowercase, sha1 or sha256. It
// returns "" for anything else.
func CommitFormat(commit string) string {
	const sha1, sha256 = 40, 64 // Digits.

	switch {
	case strings.Trim(commit, "0123456789abcdef") != "":
		return ""
	case len(commit) == sha1:
		return "sha1"
	case len(commit) == sha256:
		return "sha256"
	default:
		return ""
	}
}
