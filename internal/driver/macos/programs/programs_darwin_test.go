// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package programs_test

import (
	"errors"
	"runtime"
	"testing"

	host "go.tbhb.dev/afakt/internal/driver/macos/programs"
	"go.tbhb.dev/afakt/internal/driver/programs"
	"go.tbhb.dev/afakt/internal/driver/programs/programstest"
)

func TestFolders(t *testing.T) {
	t.Parallel()

	home := programs.Folders{
		Root:     "/Users/user/Library/Application Support/dev.afaktup",
		Commands: "/Users/user/.local/bin",
	}

	var none programs.Folders

	for name, test := range map[string]struct {
		env  map[string]string
		want programs.Folders
		err  error
	}{
		"home":          {map[string]string{"HOME": "/Users/user"}, home, nil},
		"relative home": {map[string]string{"HOME": "user"}, none, programs.ErrNoHome},
		"no home":       {nil, none, programs.ErrNoHome},
	} {
		lookup := func(name string) (string, bool) {
			value, ok := test.env[name]

			return value, ok
		}

		got, err := host.Driver{}.Folders(lookup)
		if !errors.Is(err, test.err) || got != test.want {
			t.Errorf("%s: got %+v, %v; want %+v, %v", name, got, err, test.want, test.err)
		}
	}
}

func TestNames(t *testing.T) {
	t.Parallel()

	var driver host.Driver
	if got := driver.Platform(); got != "darwin_"+runtime.GOARCH {
		t.Errorf("platform %q", got)
	}

	if got := driver.Executable("afakt"); got != "afakt" {
		t.Errorf("executable %q", got)
	}
}

func TestLinks(t *testing.T) {
	t.Parallel()
	programstest.Links(t, host.Driver{})
}
