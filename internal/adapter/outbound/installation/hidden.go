// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"os"
	"os/exec"
	"path/filepath"
)

// Hidden says why typing afakt doesn't start the installed one, or returns nothing
// if it does. Path is the value of PATH. Call it after [Installation.LinkCommands],
// which makes the folder that it looks for.
func (i Installation) Hidden(path string) string {
	const afakt = "afakt"

	var (
		first  string // What a shell starts.
		listed bool   // PATH has the folder of our commands.
	)

	for _, folder := range filepath.SplitList(path) {
		// A relative folder is another one in each place where a person types.
		if !filepath.IsAbs(folder) {
			continue
		}

		listed = listed || same(folder, i.Commands)

		if first == "" {
			// With a folder in the name, this looks only there.
			first, _ = exec.LookPath(filepath.Join(folder, afakt))
		}
	}

	switch {
	case same(first, filepath.Join(i.Commands, i.driver.Executable(afakt))):
		return ""
	case !listed:
		return i.Commands + " isn't on PATH: add it in your shell's profile"
	case first != "":
		return first + " comes first on PATH, and isn't the installed afakt"
	default:
		return ""
	}
}

// same reports whether both paths lead to one file or folder.
func same(one, other string) bool {
	oneInfo, oneErr := os.Stat(one)
	otherInfo, otherErr := os.Stat(other)

	return oneErr == nil && otherErr == nil && os.SameFile(oneInfo, otherInfo)
}
