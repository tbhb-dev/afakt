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
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

func TestLoginWiring(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	lookup := func(name string) (string, bool) {
		if name == "HOME" {
			return home, true
		}

		return "", false
	}

	var deps Deps

	deps.Process.Program, deps.Process.LookupEnv = "af-next.exe", lookup
	module := New(deps)
	options := module.loginOptions()

	if options.Program != "af-next" || options.Admin != "afakt-next" {
		t.Fatal("next binary names are missing")
	}

	_ = options.DetectAgent()

	_, err := options.Ask(t.Context(), cli.OutputMode{Format: cli.ModeHuman, Agent: true}, "", "")
	if err == nil {
		t.Fatal("an agent received a question")
	}

	testState(t, module)
}

func testState(t *testing.T, module *Module) {
	t.Helper()

	_, err := module.localState()
	if err != nil {
		t.Fatal(err)
	}

	folder := stateFolder(t)

	const key = "af.key"

	err = os.WriteFile(filepath.Join(folder, key), []byte("unreadable fixture"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	options := module.loginOptions()
	module.state = func() (*afstate.State, error) { return afstate.New(folder, nil), nil }
	err = options.SignIn(t.Context(), true, nil)

	if !errors.Is(err, identity.ErrKeyUnreadable) {
		t.Fatalf("unexpected key result: %v", err)
	}

	module.state = func() (*afstate.State, error) { return nil, os.ErrInvalid }
	err = options.SignIn(t.Context(), true, nil)

	if !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("unexpected folder result: %v", err)
	}
}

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

func TestLogoutWiring(t *testing.T) {
	t.Parallel()

	var deps Deps

	module := New(deps)
	folder := stateFolder(t)

	err := os.WriteFile(filepath.Join(folder, "af.key"), []byte("unused fixture"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	module.state = func() (*afstate.State, error) { return afstate.New(folder, nil), nil }
	_, remote, local := module.end(t.Context(), endRemote)

	err = errors.Join(remote, local)
	if err != nil {
		t.Fatal(err)
	}

	module.state = func() (*afstate.State, error) { return nil, os.ErrInvalid }
	_, _, local = module.end(t.Context(), endRemote)

	if !errors.Is(local, os.ErrInvalid) {
		t.Fatalf("sign out with an invalid folder: %v", local)
	}

	var absent identity.LocalSignIn

	err = endRemote(t.Context(), absent, spiffe.Key{})

	if !errors.Is(err, identity.ErrBrokenSignIn) {
		t.Fatalf("end a missing sign-in: %v", err)
	}
}
