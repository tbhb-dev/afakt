// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package local

import (
	"errors"
	"testing"
)

func TestAvailability(t *testing.T) {
	t.Parallel()

	for platform, want := range map[string]error{
		"darwin_arm64": nil, "linux_amd64": nil, "linux_arm64": nil,
		"windows_amd64": errUnavailable, "": errUnavailable,
	} {
		got := unavailable(platform)
		if !errors.Is(got, want) {
			t.Errorf("%q: got %v, want %v", platform, got, want)
		}
	}
}
