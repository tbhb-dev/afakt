// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package service_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/service"
)

// Tells the errortype analyzer that exec.ExitError is a pointer.
var _ error = (*exec.ExitError)(nil)

func TestUnsupported(t *testing.T) {
	t.Parallel()

	var (
		driver service.Driver = service.Unsupported{}
		job    service.Job
	)

	_, enable := driver.Enable(t.Context(), job)
	_, enabled := driver.Enabled(t.Context(), "it")

	_, process := driver.Process(t.Context(), "it")
	restart, disable := driver.Restart(t.Context(), "it"), driver.Disable(t.Context(), "it")

	signal := driver.Signal(t.Context(), "it", 1, os.Interrupt)

	for _, err := range []error{enable, enabled, process, restart, disable, signal} {
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("without a service manager: %v", err)
		}
	}
}

func TestOurs(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "definition")

	err := service.Ours(path)
	if err != nil {
		t.Errorf("no definition: %v", err)
	}

	for content, ours := range map[string]bool{"# " + service.Marker + "\n": true, "theirs": false} {
		err = os.WriteFile(path, []byte(content), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		err = service.Ours(path)
		if (err == nil) != ours {
			t.Errorf("a definition of %q: %v", content, err)
		}
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	name, err := service.Run(t.Context(), "hostname")
	if err != nil || name == "" {
		t.Errorf("hostname: %q, %v", name, err)
	}

	_, err = service.Run(t.Context(), "no-such-program")
	if !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("a missing program: %v", err)
	}

	// This test binary is a program that fails on every system, and says why.
	output, err := service.Run(t.Context(), os.Args[0], "-no-such-flag")

	if _, failed := errors.AsType[*exec.ExitError](err); !failed || output == "" ||
		!strings.Contains(err.Error(), output) {
		t.Errorf("a failing program: %q, %v", output, err)
	}
}
