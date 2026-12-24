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
	// Everyone in the container may read the certificate, and nobody may write.
	certificateFolderMode, certificateMode = 0o755, 0o444
)

// writeCertificate puts the certificate of the workload's authority into folder,
// which the container has as inContainer. Without one, nothing is there, also
// after a call that failed.
func writeCertificate(folder string, certificate *string) error {
	name := filepath.Join(folder, strings.TrimPrefix(guestconn.CACertificatePath, inContainer))
	parent := filepath.Dir(name)

	err := os.RemoveAll(parent)
	if err == nil && certificate != nil {
		err = os.Mkdir(parent, certificateFolderMode)
	}

	if err == nil && certificate != nil {
		err = errors.Join(
			os.WriteFile(name, []byte(*certificate), certificateMode),
			// The umask doesn't count.
			os.Chmod(name, certificateMode), os.Chmod(parent, certificateFolderMode),
		)
	}

	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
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
