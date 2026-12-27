// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/release"
	fileshost "go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/program"
)

// Tells the errortype analyzer how ExitError is used.
var _ error = (*exec.ExitError)(nil)

var (
	errChecked = errors.New("it didn't find and verify a release")
	errMissing = errors.New("it's missing or can't run")
	errAnswer  = errors.New("it gives another version")
)

// Try tries the programs of version that link leads to, or its afaktup.
func (i Installation) Try(ctx context.Context, link release.Program, version string) error {
	if link == release.Updater {
		return i.tryCheck(ctx, version)
	}

	return i.tryPrograms(ctx, version)
}

// tryPrograms runs each program in the folder of version with --version and
// requires a successful exit. afakt, afakt-server, afakt-worker, and
// afakt-workload must also report the release version. It leaves out afaktup,
// which has to show more than its version before it replaces the running one.
func (i Installation) tryPrograms(ctx context.Context, version string) error {
	names, err := i.programs(version)
	if err != nil {
		return err
	}

	for _, name := range names {
		path := filepath.Join(i.Folder(version), name)

		answer, err := program.Try(ctx, os.Environ(), path, "--version")

		switch name {
		case i.driver.Executable("afakt"), i.driver.Executable("afakt-server"),
			i.driver.Executable("afakt-worker"), i.driver.Executable("afakt-workload"):
			if err == nil && strings.TrimSpace(answer) != version {
				err = fmt.Errorf("%w: %.100q", errAnswer, answer)
			}
		}

		if err != nil {
			return fmt.Errorf("%s of %s: %w", name, version, err)
		}
	}

	return nil
}

// programs returns the file names of the programs of version, apart from afaktup.
// It fails without the two that nobody can work without, so an empty version
// doesn't pass.
func (i Installation) programs(version string) ([]string, error) {
	entries, err := os.ReadDir(i.Folder(version))
	if err != nil {
		return nil, fmt.Errorf("find the programs of %s: %w", version, err)
	}

	var names []string

	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("%s of %s: %w", entry.Name(), version, err)
		}

		if runs(info) && entry.Name() != i.driver.Executable("afaktup") {
			names = append(names, entry.Name())
		}
	}

	for _, name := range []string{"afakt", "afakt-workload"} {
		file := i.driver.Executable(name)
		if !slices.Contains(names, file) {
			return nil, fmt.Errorf("%s of %s: %w", file, version, errMissing)
		}
	}

	return names, nil
}

// tryCheck lets version's afaktup check for an update, so that it reads the state
// and the list, and verifies a release. It gets a copy of the state in a home
// folder of its own, so it can't spoil the state for the old one.
func (i Installation) tryCheck(ctx context.Context, version string) error {
	home, err := i.emptyStaging()
	if err != nil {
		return err
	}

	defer func() { _ = os.RemoveAll(home) }()

	env := map[string]string{"HOME": home, "XDG_DATA_HOME": home, "LOCALAPPDATA": home}

	folders, err := i.driver.Folders(func(name string) (string, bool) {
		value, found := env[name]

		return value, found
	})
	if err == nil {
		err = fileshost.New().MakePrivate(i.State())
	}

	if err == nil {
		err = os.CopyFS(New(folders, i.driver).State(), os.DirFS(i.State()))
	}

	if err != nil {
		return fmt.Errorf("copy the state: %w", err)
	}

	environ := os.Environ()
	for name, value := range env {
		environ = append(environ, name+"="+value)
	}

	path := filepath.Join(i.Folder(version), i.driver.Executable("afaktup"))

	err = checked(program.Try(ctx, environ, path, "check", "--json"))
	if err != nil {
		return fmt.Errorf("try afaktup check of %s: %w", version, err)
	}

	return nil
}

// checked fails unless afaktup check --json says that nothing is installed and that
// it found and verified a release. In an empty home folder, nothing else is right,
// so a program that does nothing and reports success fails too.
func checked(out string, err error) error {
	const updateFound = 100

	exit, exited := errors.AsType[*exec.ExitError](err)
	if err != nil && (!exited || exit.ExitCode() != updateFound) {
		return errors.Join(err)
	}

	//nolint:tagliatelle // As afaktup check writes it.
	var found struct {
		SchemaVersion string `json:"schema_version"`
		Current       string `json:"current"`
		Updater       string `json:"updater"`
		Newest        string `json:"newest"`
		Update        bool   `json:"update"`
	}

	if err == nil || json.Unmarshal([]byte(out), &found) != nil || found.SchemaVersion != "v1" ||
		found.Current+found.Updater != "" || found.Newest == "" || !found.Update {
		return fmt.Errorf("%w: %.200q", errChecked, out)
	}

	return nil
}

// runs reports whether a file is a program. Windows has no execute bit, but there
// the name of each program ends in .exe.
func runs(info os.FileInfo) bool {
	const execute = 0o111

	return info.Mode().IsRegular() &&
		(info.Mode()&execute != 0 || filepath.Ext(info.Name()) == ".exe")
}
