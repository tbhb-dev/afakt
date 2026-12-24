// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package folders

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestSocketLimit(t *testing.T) {
	t.Parallel()

	var driver Resolver

	// The limit counts bytes, and this letter has two.
	longest := strings.Repeat("s", 105) + "é"
	fits, over := driver.CheckSocket(longest), driver.CheckSocket(longest+"s")

	if fits != nil || !errors.Is(over, os.ErrInvalid) {
		t.Errorf("107 bytes: %v, 108 bytes: %v", fits, over)
	}
}
