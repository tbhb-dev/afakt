// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const repositoryConfigDir = ".afakt"

// Each case makes a checkout in the working directory, and want is a part of the
// error that loading there gives, or empty when it loads.
func TestRepositoryMetadata(t *testing.T) {
	const (
		git, pointer = ".git", "gitdir: "
		invalid      = "invalid Git directory"
	)

	file := func(name, text string) error { return os.WriteFile(name, []byte(text), 0o600) }
	folder := func(name string) error { return os.MkdirAll(name, 0o700) }

	for name, test := range map[string]struct {
		make func() error
		in   string
		want string
	}{
		"inside .git": {func() error { return folder(git) }, git, ""},
		"a link to itself": {
			func() error { return os.Symlink(git, git) }, "", "discover repository",
		},
		"no pointer": {func() error { return file(git, "elsewhere") }, "", invalid},
		"a pointer to nothing": {
			func() error { return file(git, pointer+"missing") }, "", "resolve Git metadata",
		},
		"a pointer to a file": {
			func() error { return file(git, pointer+git) }, "", invalid,
		},
		"a folder for commondir": {
			func() error { return folder(filepath.Join(git, "commondir")) }, "", "read Git metadata",
		},
		"a file for .afakt": {
			func() error { return errors.Join(folder(git), file(repositoryConfigDir, "")) }, "", "inspect config",
		},
		"a link for .afakt": {
			func() error { return errors.Join(folder(git), os.Symlink(git, repositoryConfigDir)) }, "", "symlinks",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())

			err := test.make()
			if err != nil {
				t.Skip("this system can't make the checkout:", err)
			}

			if test.in != "" {
				t.Chdir(test.in)
			}

			_, err = loader(nil, nil, false).LoadFlags(nil, noEnv, 8080)

			failed := err != nil
			if failed != (test.want != "") || failed && !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %v, want %q", err, test.want)
			}
		})
	}
}
