// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afremote connects to the server for af sign-ins.
package afremote

import (
	"regexp"
	"strings"
)

// Computer cleans the hostname for the af API.
func Computer(hostname string) string {
	name := invalidComputer.ReplaceAllString(strings.ToLower(hostname), "")
	if name == "" {
		return "unknown"
	}

	const maxName = 63

	return name[:min(len(name), maxName)]
}

var invalidComputer = regexp.MustCompile(`[^a-z0-9.-]+`)
