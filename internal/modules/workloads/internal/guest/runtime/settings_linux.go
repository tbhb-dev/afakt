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

	guestconn "go.tbhb.dev/afakt/internal/guestclient"
)

const (
	// inContainer is where a container has ownFolder.
	inContainer = "/.afakt"
	// Everyone in the container may read the certificate, and nobody may write.
	certificateMode, certificateFolder = 0o444, 0o755
)

// writeCertificate puts the certificate of the workload's authority into folder,
// which the container has as inContainer. Without one, nothing is there, also
// after a call that failed.
func writeCertificate(folder string, certificate *string) error {
	name := filepath.Join(folder, strings.TrimPrefix(guestconn.CACertificatePath, inContainer))
	parent := filepath.Dir(name)

	err := os.RemoveAll(parent)
	if err == nil && certificate == nil {
		return nil
	}

	if err == nil {
		err = os.Mkdir(parent, certificateFolder) //nolint:gosec // The run user has to get in.
	}

	if err == nil {
		err = fillCertificate(parent, name, *certificate)
	}

	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}

	return nil
}

// fillCertificate writes the file name in the new folder parent. After an error,
// it removes both, so that a part of a certificate never stays.
func fillCertificate(parent, name, certificate string) error {
	err := os.WriteFile(name, []byte(certificate), private)
	if err == nil {
		//nolint:gosec // The run user reads it, whatever the umask is.
		err = errors.Join(os.Chmod(name, certificateMode), os.Chmod(parent, certificateFolder))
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
