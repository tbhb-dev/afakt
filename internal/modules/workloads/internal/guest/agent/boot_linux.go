// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	httpguest "go.tbhb.dev/afakt/internal/httpapi/guest"
)

// The boot files, which the host appends to the initramfs of one boot: its own certificate in DER, and the guest's
// certificate and key in PEM.
const (
	hostFile   = "host.der"
	clientFile = "client.pem"
	keyFile    = "client.key"
)

// readIdentity reads the boot files in folder and deletes them, also after an error, so that the guest's key stays
// only in memory. An error names the file and holds no byte of the key.
func readIdentity(folder string) (httpguest.Identity, error) {
	paths := []string{
		filepath.Join(
			folder,
			hostFile,
		),
		filepath.Join(folder, clientFile),
		filepath.Join(folder, keyFile),
	}

	identity, err := parseIdentity(paths[0], paths[1], paths[2])

	for _, path := range paths {
		removed := os.Remove(path)
		if !errors.Is(removed, fs.ErrNotExist) {
			err = errors.Join(err, removed)
		}
	}

	if err != nil {
		return httpguest.Identity{}, fmt.Errorf("boot files: %w", err)
	}

	return identity, nil
}

func parseIdentity(hostPath, clientPath, keyPath string) (httpguest.Identity, error) {
	var identity httpguest.Identity

	host, errHost := os.ReadFile(filepath.Clean(hostPath))
	client, errClient := os.ReadFile(filepath.Clean(clientPath))
	key, errKey := os.ReadFile(filepath.Clean(keyPath))

	err := errors.Join(errHost, errClient, errKey)
	if err != nil {
		return identity, err
	}

	_, err = x509.ParseCertificate(host)
	if err != nil {
		return identity, fmt.Errorf("%s: %w", hostPath, err)
	}

	identity.Host = host

	identity.Certificate, err = tls.X509KeyPair(client, key)
	if err != nil {
		return identity, fmt.Errorf("%s with %s: %w", clientPath, keyPath, err)
	}

	return identity, nil
}
