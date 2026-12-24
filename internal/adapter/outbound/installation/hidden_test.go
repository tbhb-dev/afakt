// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/installation"
)

func TestHidden(t *testing.T) {
	t.Parallel()

	inst, other, linked := install(t, "v1"), t.TempDir(), t.TempDir()
	use(t, inst, installation.Current, "v1")
	check(t, inst.LinkCommands())

	ours, theirs := filepath.Join(inst.Commands, "afakt"), filepath.Join(other, "afakt")
	program := script{"", programMode}
	program.write(t, filepath.Join(inst.Folder("v1"), "afakt"))
	program.write(t, theirs)
	check(t, os.Symlink(ours, filepath.Join(linked, "afakt")))

	here, err := os.Getwd()
	check(t, err)

	relative, err := filepath.Rel(here, other)
	check(t, err)

	missing := inst.Commands + " isn't on PATH: add it in your shell's profile"
	first := theirs + " comes first on PATH, and isn't the installed afakt"

	for name, test := range map[string]struct {
		path []string
		want string
	}{
		"nothing on PATH":               {nil, missing},
		"only another one":              {[]string{other}, missing},
		"another one first":             {[]string{other, inst.Commands}, first},
		"ours first":                    {[]string{t.TempDir(), inst.Commands, other}, ""},
		"a link to ours":                {[]string{linked, other}, ""},
		"a relative folder says little": {[]string{relative, inst.Commands}, ""},
	} {
		got := inst.Hidden(strings.Join(test.path, string(os.PathListSeparator)))
		if got != test.want {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}

	// Without a program behind our link, a shell finds none, and PATH isn't why.
	check(t, os.Remove(filepath.Join(inst.Folder("v1"), "afakt")))

	if got := inst.Hidden(inst.Commands); got != "" {
		t.Errorf("with a broken link: %q", got)
	}
}
