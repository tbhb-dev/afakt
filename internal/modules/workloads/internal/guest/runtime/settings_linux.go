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

	"github.com/containerd/continuity/fs"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	// inContainer is where a container has ownFolder.
	inContainer = "/.afakt"
	// Everyone in the container may read the certificate, and nobody may write.
	certificateMode, certificateFolder = 0o444, 0o755
	certificatePrivateFolder           = 0o700
)

// writeCertificate installs the authority and the combined trust bundle in the
// folder mounted at /.afakt. An empty authority clears both files.
func writeCertificate(folder, image, certificate string) error {
	name := filepath.Join(folder, strings.TrimPrefix(workloads.GuestCACertificatePath, inContainer))
	parent := filepath.Dir(name)

	err := os.RemoveAll(parent)
	if err == nil && certificate == "" {
		return nil
	}

	if err == nil {
		err = os.Mkdir(parent, certificatePrivateFolder)
	}

	if err == nil {
		err = fillCertificates(parent, name, image, certificate)
	}

	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}

	return nil
}

// fillCertificates removes both files if either one cannot be installed.
func fillCertificates(parent, name, image, certificate string) error {
	roots, err := imageRoots(image)
	if err == nil {
		err = writePEM(name, certificate)
	}

	if err == nil {
		bundle := certificate
		if roots != "" {
			bundle = strings.TrimSuffix(roots, "\n") + "\n" + certificate
		}

		err = writePEM(filepath.Join(parent, filepath.Base(workloads.GuestCABundlePath)), bundle)
	}

	if err == nil {
		//nolint:gosec // The directory is shared with the workload user.
		err = os.Chmod(parent, certificateFolder)
	}

	if err != nil {
		return errors.Join(err, os.RemoveAll(parent))
	}

	return nil
}

func writePEM(name, pem string) error {
	err := os.WriteFile(name, []byte(pem), private)
	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}

	//nolint:gosec // Workload users need read access regardless of umask.
	return errors.Join(os.Chmod(name, certificateMode))
}

// imageRoots reads the first system bundle from the image. Path resolution keeps
// absolute symlink targets inside the image, as when the container opens them.
func imageRoots(image string) (string, error) {
	for _, bundle := range []string{
		"/etc/ssl/certs/ca-certificates.crt", // Alpine, Debian, Ubuntu
		"/etc/pki/tls/certs/ca-bundle.crt",   // Fedora and derivatives
		"/etc/ssl/ca-bundle.pem",             // openSUSE
		"/etc/pki/tls/cacert.pem",
		"/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem",
		"/etc/ssl/cert.pem",
	} {
		name, err := fs.RootPath(image, bundle)
		if err != nil {
			return "", fmt.Errorf("resolve image system roots %s: %w", bundle, err)
		}

		info, err := os.Stat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil {
			return "", fmt.Errorf("stat image system roots %s: %w", bundle, err)
		}

		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("image system roots %s: %w", bundle, os.ErrInvalid)
		}

		data, err := os.ReadFile(filepath.Clean(name))
		if err != nil {
			return "", fmt.Errorf("read image system roots %s: %w", bundle, err)
		}

		return string(data), nil
	}

	return "", nil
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
