// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package layers_test

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// commandCode is where a command of the new tree is: a module's cli folders, and the
// packages of the -next programs.
var commandCode = regexp.MustCompile(`^(internal/modules/[^/]+/internal/cli|cmd/[^/]+-next)/`)

// A command asks the terminal through internal/platform, so that one place knows the
// library.
func TestTerminalLibrary(t *testing.T) {
	t.Parallel()

	repository := os.DirFS("../..")

	names, err := goFiles(repository)
	if err != nil {
		t.Fatal(err)
	}

	read := 0

	for _, name := range names {
		if !commandCode.MatchString(name) || strings.HasSuffix(name, "_test.go") {
			continue
		}

		file, err := parse(repository, name)
		if err != nil {
			t.Fatal(err)
		}

		read++

		for _, imported := range file.code.Imports {
			if imported.Path.Value == `"golang.org/x/term"` {
				t.Errorf("%s imports golang.org/x/term. Use internal/platform/cli or "+
					"internal/platform/cliprompt", name)
			}
		}
	}

	// A test that reads nothing would pass.
	if read == 0 {
		t.Error("found no code of a command")
	}
}
