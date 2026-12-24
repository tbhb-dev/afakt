// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/support/program"
)

var (
	errMissing = errors.New("it's missing or can't run")
	errAnswer  = errors.New("it gives another version")
)

// TryPrograms runs each program in the folder of version, and fails unless each
// answers --version with exactly that. It leaves out afaktup, which has to show
// more than its version before it replaces the running one.
func (i Installation) TryPrograms(ctx context.Context, version string) error {
	names, err := i.programs(version)
	if err != nil {
		return err
	}

	for _, name := range names {
		path := filepath.Join(i.Folder(version), name)

		answer, err := program.Try(ctx, os.Environ(), path, "--version")
		if err == nil && strings.TrimSpace(answer) != version {
			err = fmt.Errorf("%w: %.100q", errAnswer, answer)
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

// runs reports whether a file is a program. Windows has no execute bit, but there
// the name of each program ends in .exe.
func runs(info os.FileInfo) bool {
	const execute = 0o111

	return info.Mode().IsRegular() &&
		(info.Mode()&execute != 0 || filepath.Ext(info.Name()) == ".exe")
}
