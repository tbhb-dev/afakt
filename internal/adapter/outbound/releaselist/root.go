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
	"slices"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/trustedmetadata"
)

// A yearly renewal has a month to spare.
const rootLife = 400 * day

const keyBlock = "PRIVATE KEY"

var (
	errRootKey = errors.New("the key did not sign the current root")
	errOnline  = errors.New("the online key cannot sign every role of the list")
)

// onlineRoles are the roles that the online key signs.
func onlineRoles() []string {
	return []string{metadata.TARGETS, metadata.SNAPSHOT, metadata.TIMESTAMP}
}

// ParseKey reads one Ed25519 private key in a PKCS #8 PEM block.
func ParseKey(text string) (ed25519.PrivateKey, bool) {
	block, rest := pem.Decode([]byte(text))
	if block == nil || block.Type != keyBlock || len(bytes.TrimSpace(rest)) != 0 {
		return nil, false
	}

	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := parsed.(ed25519.PrivateKey)

	return key, ok && err == nil
}

// EncodeKey writes a key in the form that ParseKey reads.
func EncodeKey(key ed25519.PrivateKey) (string, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", fmt.Errorf("encode key: %w", err)
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: keyBlock, Headers: nil, Bytes: der})), nil
}

// CreateRoot makes the first root file of a list.
func CreateRoot(rootKey, online ed25519.PrivateKey, now time.Time) ([]byte, error) {
	now = now.UTC().Truncate(time.Second)
	root := metadata.Root(now.Add(rootLife))

	public, err := metadata.KeyFromPublicKey(rootKey.Public())
	if err == nil {
		err = errors.Join(root.Signed.AddKey(public, metadata.ROOT), setOnline(root, online))
	}

	if err != nil {
		return nil, fmt.Errorf("make root: %w", err)
	}

	return seal(root, rootKey, online, nil, now)
}

// RenewRoot makes the version after current, which may have expired, and
// returns that version too. It keeps the online key, unless online isn't nil.
func RenewRoot(current []byte, rootKey, online ed25519.PrivateKey, now time.Time) (
	[]byte, int64, error,
) {
	now = now.UTC().Truncate(time.Second)

	previous, err := trustedmetadata.New(current)
	if err != nil {
		return nil, 0, fmt.Errorf("verify current root: %w", err)
	}

	// A second copy to change, since previous has to stay as it is.
	next, err := metadata.Root().FromBytes(current)
	if err == nil && next != nil && online != nil {
		err = setOnline(next, online)
	}

	if err != nil || next == nil {
		return nil, 0, fmt.Errorf("renew current root: %w", errors.Join(errRoot, err))
	}

	next.ClearSignatures()
	next.Signed.Version++
	next.Signed.Expires = now.Add(rootLife)

	data, err := seal(next, rootKey, online, previous, now)

	return data, next.Signed.Version, err
}

// setOnline makes online the only key of the roles that it signs.
func setOnline(root *metadata.Metadata[metadata.RootType], online ed25519.PrivateKey) error {
	public, err := metadata.KeyFromPublicKey(online.Public())

	for _, name := range onlineRoles() {
		if role := root.Signed.Roles[name]; role != nil {
			for _, id := range slices.Clone(role.KeyIDs) {
				err = errors.Join(err, root.Signed.RevokeKey(id, name))
			}
		}

		if err == nil {
			err = root.Signed.AddKey(public, name)
		}
	}

	if err != nil {
		return fmt.Errorf("name the online key: %w", err)
	}

	return nil
}

// seal signs root and returns its bytes, once they pass the checks that a
// client and a publish will make.
func seal(
	root *metadata.Metadata[metadata.RootType], rootKey, online ed25519.PrivateKey,
	previous *trustedmetadata.TrustedMetadata, now time.Time,
) ([]byte, error) {
	err := sign(root, rootKey)
	if err != nil {
		return nil, err
	}

	data, err := root.ToBytes(true)
	if err != nil {
		return nil, fmt.Errorf("encode root: %w", err)
	}

	// A client that trusts the current root has to accept the next one.
	if previous != nil {
		_, err = previous.UpdateRoot(data)
		if err != nil {
			return nil, errors.Join(errRootKey, err)
		}
	}

	return data, usable(data, online, now)
}

// usable checks that release-list can sign a list under the root in data.
func usable(data []byte, online ed25519.PrivateKey, now time.Time) error {
	root, ids, err := trust(data, now)
	if err != nil {
		return err
	}

	probe := metadata.Timestamp(now)
	if online != nil {
		err = sign(probe, online)
	}

	for _, name := range onlineRoles() {
		role := root.Signed.Roles[name]
		if err != nil || role == nil || role.Threshold != 1 || len(ids) != 1 ||
			!slices.Equal(role.KeyIDs, ids) || root.Signed.Keys[ids[0]] == nil {
			return errors.Join(errOnline, err)
		}

		if online != nil {
			err = root.VerifyDelegate(name, probe)
			if err != nil {
				return errors.Join(errOnline, err)
			}
		}
	}

	return nil
}

func sign(data signable, key ed25519.PrivateKey) error {
	signer, err := signature.LoadSigner(key, crypto.Hash(0))
	if err == nil {
		_, err = data.Sign(signer)
	}

	if err != nil {
		return fmt.Errorf("sign: %w", err)
	}

	return nil
}
