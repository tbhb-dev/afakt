// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package local

import (
	"errors"
	"strings"

	"go.tbhb.dev/afakt/internal/driver/programs/host"
)

var errUnavailable = errors.New("local workloads require macOS or Linux")

// Unavailable returns an error if this system can't run local workloads.
func Unavailable() error { return unavailable(host.Driver{}.Platform()) }

// unavailable takes a platform such as darwin_arm64.
func unavailable(platform string) error {
	system, _, _ := strings.Cut(platform, "_")
	if system == "darwin" || system == "linux" {
		return nil
	}

	return errUnavailable
}
