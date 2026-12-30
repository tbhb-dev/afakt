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

var errRoles = errors.New("the online roles need one key, and the root role another")

// ParseKey reads one Ed25519 private key in a PKCS #8 PEM block.
func (Signer) ParseKey(text string) (ed25519.PrivateKey, bool) {
	block, rest := pem.Decode([]byte(text))
	if block == nil || block.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, false
	}

	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := parsed.(ed25519.PrivateKey)

	return key, ok && err == nil
}

// CreateRoot writes the first root file of a list to path.
func (s Signer) CreateRoot(path string, rootKey, online ed25519.PrivateKey) error {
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

	return seal(path, root, rootKey, nil, s.Now())
}

// RenewRoot reads the current root file, which may have expired, writes the
// next version beside it, and returns that file's path. The next version has
// the same keys, unless online isn't nil: then that is its only online key.
func (s Signer) RenewRoot(
	current string, rootKey, online ed25519.PrivateKey,
) (string, error) {
	data, readErr := os.ReadFile(filepath.Clean(current))
	previous, previousErr := trustedmetadata.New(data)
	// A second copy to change, since previous has to stay as it is.
	next, nextErr := metadata.Root().FromBytes(data)

	err := errors.Join(readErr, previousErr, nextErr)
	if err != nil || next == nil {
		return "", fmt.Errorf("verify current root: %w", err)
	}

	if online != nil {
		err = replaceOnline(next, online)
		if err != nil {
			return "", err
		}
	}

	next.ClearSignatures()
	next.Signed.Version++
	path := filepath.Join(filepath.Dir(current), fmt.Sprintf("%d.root.json", next.Signed.Version))

	return path, seal(path, next, rootKey, previous, s.Now())
}

// replaceOnline makes key the one key of every online role of root.
func replaceOnline(root *metadata.Metadata[metadata.RootType], key ed25519.PrivateKey) error {
	public, err := metadata.KeyFromPublicKey(key.Public())

	for _, name := range []string{metadata.TARGETS, metadata.SNAPSHOT, metadata.TIMESTAMP} {
		if role := root.Signed.Roles[name]; role != nil {
			for _, id := range slices.Clone(role.KeyIDs) {
				err = errors.Join(err, root.Signed.RevokeKey(id, name))
			}
		}

		err = errors.Join(err, root.Signed.AddKey(public, name))
	}

	if err != nil {
		return fmt.Errorf("replace the online key: %w", err)
	}

	return nil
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
	own := root.Signed.Roles[metadata.ROOT]

	for _, name := range []string{metadata.TARGETS, metadata.SNAPSHOT, metadata.TIMESTAMP} {
		role := root.Signed.Roles[name]
		if role == nil || role.Threshold != 1 || len(ids) != 1 || !slices.Equal(role.KeyIDs, ids) ||
			own == nil || slices.Contains(own.KeyIDs, ids[0]) {
			return errRoles
		}
	}

	return nil
}
