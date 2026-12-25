// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	// inContainer is where a container has ownFolder.
	inContainer = "/.afakt"
	// Everyone in the container may read a file of writeFile, and nobody may
	// write it.
	fileMode, fileFolder = 0o444, 0o755
)

// WriteNetworkStatement says in the container that afakt closed the network, and
// that programs can reach only names. Agents read it as instructions.
func WriteNetworkStatement(names []string) error {
	return writeFile(ownFolder, guestconn.NetworkStatementPath, new(networkStatement(names)))
}

func networkStatement(names []string) string {
	reach := "Programs here can't reach any other computer: " +
		"every lookup of a name and every connection fails at once."
	if len(names) > 0 {
		reach = "Programs here can reach only " + strings.Join(names, ", ") +
			": every other lookup of a name and every other connection fails at once."
	}

	return "afakt closed this workload's network on purpose. This isn't a fault.\n" +
		reach + "\n" +
		"Connections inside the workload, such as to localhost, work.\n\n" +
		"No proxy, DNS, certificate or mirror setting changes this, and neither does another try.\n" +
		"If a task needs something from the network, such as a package, " +
		"stop and say that afakt closed the network.\n"
}

// writeFile puts text into the file that the container has as path, under
// folder, which the container has as inContainer. The file's own folder gets
// nothing else. Without a text, neither is there, also after a call that failed.
func writeFile(folder, path string, text *string) error {
	name := filepath.Join(folder, strings.TrimPrefix(path, inContainer))
	parent := filepath.Dir(name)

	err := os.RemoveAll(parent)
	if err == nil && text == nil {
		return nil
	}

	if err == nil {
		err = os.Mkdir(parent, fileFolder) //nolint:gosec // The run user has to get in.
	}

	if err == nil {
		err = fillFile(parent, name, *text)
	}

	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}

	return nil
}

// fillFile writes the file name in the new folder parent. After an error, it
// removes both, so that a part of a text never stays.
func fillFile(parent, name, text string) error {
	err := os.WriteFile(name, []byte(text), private)
	if err == nil {
		//nolint:gosec // The run user reads it, whatever the umask is.
		err = errors.Join(os.Chmod(name, fileMode), os.Chmod(parent, fileFolder))
	}

	if err != nil {
		return errors.Join(err, os.RemoveAll(parent))
	}

	return nil
}

// environment merges lists of variables. Each name is there once, at its first
// place and with its last value.
func environment(lists ...[]string) []string {
	all, places := slices.Concat(lists...), map[string]int{}
	merged := make([]string, 0, len(all))

	for _, variable := range all {
		name, _, _ := strings.Cut(variable, "=")

		place, known := places[name]
		if known {
			merged[place] = variable

			continue
		}

		places[name] = len(merged)
		merged = append(merged, variable)
	}

	return merged
}
