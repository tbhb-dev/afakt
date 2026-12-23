// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releaselist

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/trustedmetadata"
)

// A yearly renewal has a month to spare.
const rootLife = 400 * day

var (
	errOnline = errors.New("one key cannot sign every online role of the list")
	errShared = errors.New("the root key cannot also sign the list online")
)

// ParseKey reads one Ed25519 private key in a PKCS #8 PEM block.
func ParseKey(text string) (ed25519.PrivateKey, bool) {
	block, rest := pem.Decode([]byte(text))
	if block == nil || block.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, false
	}

	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := parsed.(ed25519.PrivateKey)

	return key, ok && err == nil
}

// CreateRoot writes the first root file of a list to path.
func CreateRoot(path string, rootKey, online ed25519.PrivateKey, now time.Time) error {
	root := metadata.Root()

	var failed error

	for name, key := range map[string]ed25519.PrivateKey{
		metadata.ROOT: rootKey, metadata.TARGETS: online,
		metadata.SNAPSHOT: online, metadata.TIMESTAMP: online,
	} {
		public, err := metadata.KeyFromPublicKey(key.Public())
		failed = errors.Join(failed, err, root.Signed.AddKey(public, name))
	}

	if failed != nil {
		return fmt.Errorf("make root: %w", failed)
	}

	return seal(path, root, rootKey, nil, now)
}

// RenewRoot reads the current root file, which may have expired, and writes
// the next version beside it, with the same keys.
func RenewRoot(current string, rootKey ed25519.PrivateKey, now time.Time) error {
	data, readErr := os.ReadFile(filepath.Clean(current))
	previous, previousErr := trustedmetadata.New(data)
	// A second copy to change, since previous has to stay as it is.
	next, nextErr := metadata.Root().FromBytes(data)

	err := errors.Join(readErr, previousErr, nextErr)
	if err != nil || next == nil {
		return fmt.Errorf("verify current root: %w", err)
	}

	next.ClearSignatures()
	next.Signed.Version++
	name := fmt.Sprintf("%d.root.json", next.Signed.Version)

	return seal(filepath.Join(filepath.Dir(current), name), next, rootKey, previous, now)
}

// seal signs root and writes it to path, which it never replaces, once it
// passes the checks that a client and a publish will make.
func seal(
	path string, root *metadata.Metadata[metadata.RootType], rootKey ed25519.PrivateKey,
	previous *trustedmetadata.TrustedMetadata, now time.Time,
) error {
	root.Signed.Expires = now.UTC().Truncate(time.Second).Add(rootLife)

	signer, signerErr := signature.LoadSigner(rootKey, crypto.Hash(0))
	_, signErr := root.Sign(signer)
	data, dataErr := root.ToBytes(true)

	err := errors.Join(signerErr, signErr, dataErr)
	if err != nil {
		return fmt.Errorf("sign root: %w", err)
	}

	// A client that trusts the current root has to accept the next one.
	if previous != nil {
		_, err = previous.UpdateRoot(data)
		if err != nil {
			return fmt.Errorf("the key did not sign the current root: %w", err)
		}
	}

	trusted, ids, err := trust(data, now)
	if err != nil {
		return err
	}

	err = fits(trusted, ids)
	if err != nil {
		return err
	}

	return write(path, data, os.O_EXCL)
}

// fits reports whether the roles of root suit a list whose online key has ids. A
// publish signs every online role with the one key of the targets role.
func fits(root *metadata.Metadata[metadata.RootType], ids []string) error {
	for _, name := range []string{metadata.TARGETS, metadata.SNAPSHOT, metadata.TIMESTAMP} {
		role := root.Signed.Roles[name]
		if role == nil || role.Threshold != 1 || len(ids) != 1 || !slices.Equal(role.KeyIDs, ids) {
			return errOnline
		}
	}

	signing := root.Signed.Roles[metadata.ROOT]
	if signing == nil || slices.Contains(signing.KeyIDs, ids[0]) {
		return errShared
	}

	return nil
}
