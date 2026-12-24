// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package folders

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareDirectory(t *testing.T) {
	t.Parallel()

	var driver Resolver

	path := filepath.Join(t.TempDir(), "parent", "created")
	// A second start finds the directory in place.
	err := errors.Join(driver.PrepareDirectory(path), driver.PrepareDirectory(path))

	info, statErr := os.Stat(path)
	if err != nil || statErr != nil || !info.IsDir() {
		t.Errorf("created: %v, %v, %v", err, info, statErr)
	}
}

func TestSocketLimit(t *testing.T) {
	t.Chdir(t.TempDir()) // A relative path has the same length everywhere.

	var driver Resolver

	// The limit counts bytes, and this letter has two.
	longest := strings.Repeat("s", 105) + "é"

	for path, want := range map[string]error{longest: nil, longest + "s": os.ErrInvalid} {
		checked := driver.CheckSocket(path)
		listener, bound := new(net.ListenConfig).Listen(t.Context(), "unix", path)

		if !errors.Is(checked, want) || (bound == nil) != (want == nil) {
			t.Errorf("%d bytes: check %v, bind %v", len(path), checked, bound)
		}

		if bound == nil {
			_ = listener.Close()
		}
	}
}
