// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

func stateFolder(t *testing.T) string {
	t.Helper()

	folder := filepath.Join(t.TempDir(), "af")

	err := folders.PrepareDirectory(folder)
	if err != nil {
		t.Fatal(err)
	}

	return folder
}

func TestAuthHelp(t *testing.T) {
	t.Parallel()

	var deps Deps

	module := New(deps)
	root := new(cobra.Command)
	root.SetOut(io.Discard)
	root.SetArgs([]string{"auth"})
	module.RegisterCLI(root)

	err := root.ExecuteContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
}

func TestStatusWiring(t *testing.T) {
	t.Parallel()

	var deps Deps

	deps.Process.LookupEnv = func(string) (string, bool) { return "", false }
	module := New(deps)
	options := module.statusOptions()
	_ = options.Computer()
	_ = options.Agent()

	folder := stateFolder(t)
	marker := filepath.Join(folder, ".afakt")
	module.marker = marker
	module.folder = func() (string, error) { return folder, nil }
	_, _, err := options.Inspect()

	if !errors.Is(err, identity.ErrNotSignedIn) {
		t.Fatalf("inspect without a sign-in: %v", err)
	}

	module.marker = folder
	module.folder = func() (string, error) { return "", os.ErrInvalid }
	_, _, err = options.Inspect()

	if !errors.Is(err, identity.ErrInWorkload) {
		t.Fatalf("inspect in a workload: %v", err)
	}

	module.marker = marker
	_, _, err = options.Inspect()

	if !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("inspect with an invalid folder: %v", err)
	}
}
