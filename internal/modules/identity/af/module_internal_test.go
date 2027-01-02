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
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afstate"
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
	module.state = func() (*afstate.State, error) { return afstate.New(folder, nil), nil }
	_, _, err := options.Inspect()

	if !errors.Is(err, identity.ErrNotSignedIn) {
		t.Fatalf("inspect without a sign-in: %v", err)
	}

	module.state = func() (*afstate.State, error) { return nil, os.ErrInvalid }
	_, _, err = options.Inspect()

	if !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("inspect with an invalid folder: %v", err)
	}
}
