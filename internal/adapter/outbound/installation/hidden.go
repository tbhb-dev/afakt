// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
)

// Hidden says why typing afakt doesn't start the installed one, or returns nothing
// if it does. Path is the value of PATH. Call it after [Installation.Link],
// which makes the folder that it looks for.
func (i Installation) Hidden(_ context.Context, path string) string {
	const afakt = "afakt"

	var (
		first   string // What a shell starts.
		listed  bool   // PATH has the folder of our commands.
		reached bool   // A shell looks into that folder.
	)

	for _, folder := range filepath.SplitList(path) {
		// A relative folder is another one in each place where a person types.
		if !filepath.IsAbs(folder) {
			continue
		}

		listed = listed || sameFile(folder, i.Commands)

		if first == "" {
			// With a folder in the name, this looks only there.
			first, _ = exec.LookPath(filepath.Join(folder, afakt))
			reached = listed
		}
	}

	command := filepath.Join(i.Commands, i.driver.Executable(afakt))

	switch {
	case sameFile(first, command):
		return ""
	case !listed:
		return i.Commands + " isn't on PATH: add it in your shell's profile"
	case first == "":
		return "" // There's no other afakt, so PATH isn't why.
	case reached:
		return command + " leads to no program, so " + first + " starts"
	default:
		return first + " comes first on PATH, and isn't the installed afakt"
	}
}

// sameFile reports whether both paths lead to one file or folder.
func sameFile(one, other string) bool {
	oneInfo, oneErr := os.Stat(one)
	otherInfo, otherErr := os.Stat(other)

	return oneErr == nil && otherErr == nil && os.SameFile(oneInfo, otherInfo)
}
