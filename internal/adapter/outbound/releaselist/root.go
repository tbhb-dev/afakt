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
	"slices"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/trustedmetadata"
)

// A yearly renewal has a month to spare.
const rootLife = 400 * day

var errOnline = errors.New("one key cannot sign every online role of the list")

// onlineRoles are the roles that the online key signs.
func onlineRoles() []string {
	return []string{metadata.TARGETS, metadata.SNAPSHOT, metadata.TIMESTAMP}
}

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

// CreateRoot makes the first root file of a list.
func CreateRoot(rootKey, online ed25519.PrivateKey, now time.Time) ([]byte, error) {
	root := metadata.Root()
	public, rootErr := metadata.KeyFromPublicKey(rootKey.Public())
	other, onlineErr := metadata.KeyFromPublicKey(online.Public())
	err := errors.Join(rootErr, onlineErr, root.Signed.AddKey(public, metadata.ROOT))

	for _, name := range onlineRoles() {
		err = errors.Join(err, root.Signed.AddKey(other, name))
	}

	if err != nil {
		return nil, fmt.Errorf("make root: %w", err)
	}

	return seal(root, rootKey, nil, now)
}

// RenewRoot makes the version after current, which may have expired, with the
// same keys, and returns that version too.
func RenewRoot(current []byte, rootKey ed25519.PrivateKey, now time.Time) ([]byte, int64, error) {
	previous, previousErr := trustedmetadata.New(current)
	// A second copy to change, since previous has to stay as it is.
	next, nextErr := metadata.Root().FromBytes(current)

	err := errors.Join(previousErr, nextErr)
	if err != nil || next == nil {
		return nil, 0, fmt.Errorf("verify current root: %w", err)
	}

	next.ClearSignatures()
	next.Signed.Version++

	data, err := seal(next, rootKey, previous, now)

	return data, next.Signed.Version, err
}

// SaveRoot writes a root file, which never replaces one.
func SaveRoot(path string, data []byte) error {
	return write(path, data, os.O_EXCL)
}

// seal signs root and returns its bytes, once they pass the checks that a
// client and a publish will make.
func seal(
	root *metadata.Metadata[metadata.RootType], rootKey ed25519.PrivateKey,
	previous *trustedmetadata.TrustedMetadata, now time.Time,
) ([]byte, error) {
	root.Signed.Expires = now.UTC().Truncate(time.Second).Add(rootLife)

	signer, err := signature.LoadSigner(rootKey, crypto.Hash(0))
	if err == nil {
		_, err = root.Sign(signer)
	}

	data, dataErr := root.ToBytes(true)

	err = errors.Join(err, dataErr)
	if err != nil {
		return nil, fmt.Errorf("sign root: %w", err)
	}

	// A client that trusts the current root has to accept the next one.
	if previous != nil {
		_, err = previous.UpdateRoot(data)
		if err != nil {
			return nil, fmt.Errorf("the key did not sign the current root: %w", err)
		}
	}

	trusted, ids, err := trust(data, now)
	if err != nil {
		return nil, err
	}

	// A publish signs every online role with the one key of the targets role.
	for _, name := range onlineRoles() {
		role := trusted.Signed.Roles[name]
		if role == nil || role.Threshold != 1 || len(ids) != 1 || !slices.Equal(role.KeyIDs, ids) {
			return nil, errOnline
		}
	}

	return data, nil
}
