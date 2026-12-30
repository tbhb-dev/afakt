// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

// CommandImages returns the digests tested with the command hook in a workload.
func CommandImages() []string {
	return []string{
		// The arm64 manifest of afakt-workload-agents v0.1.0-dev.8462_77d2579. Its index isn't
		// here, because that would let in the image for amd64, which hasn't passed the tests.
		"sha256:578f28ba0712493b2eaa7f4c2cc9d13d87b63d98cab9ad8442f63de961f59452",
	}
}
