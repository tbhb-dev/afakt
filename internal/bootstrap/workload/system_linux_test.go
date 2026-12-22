// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload //nolint:testpackage // Check arm64 without an arm64 runner.

import (
	"errors"
	"testing"
)

func TestCheckArch(t *testing.T) {
	t.Parallel()

	err := checkArch("arm64")
	if !errors.Is(err, errNoDriver) {
		t.Errorf("arm64: %v; want %v", err, errNoDriver)
	}

	err = checkArch("amd64")
	if err != nil {
		t.Errorf("amd64: %v", err)
	}
}
