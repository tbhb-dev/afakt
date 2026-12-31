// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktrelease

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktrelease/root/create"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktrelease/root/renew"
)

var (
	errNotPipe = errors.New(
		"standard output is not a pipe: pipe the private keys into their store",
	)
	// It carries no part of its input, which is the key.
	errRootKey = errors.New(
		"RELEASE_ROOT_KEY is not one Ed25519 private key in a PKCS #8 PEM block",
	)
)

type rootSigner interface {
	ParseKey(text string) (ed25519.PrivateKey, bool)
	CreateRoot(path string, rootKey, online ed25519.PrivateKey) error
	RenewRoot(current string, rootKey, online ed25519.PrivateKey) (string, error)
}

func runCreate(list rootSigner, opts create.Options) error {
	if !opts.Pipe {
		return errNotPipe
	}

	rootKey, rootText, rootErr := newKey()
	online, onlineText, onlineErr := newKey()

	err := errors.Join(rootErr, onlineErr)
	if err != nil {
		return err
	}

	err = list.CreateRoot(opts.Root, rootKey, online)
	if err != nil {
		return fmt.Errorf("create: %w", err)
	}

	keys := map[string]string{"root": rootText, "online": onlineText}

	return handOver(opts.Stdout, opts.Root, keys)
}

func newKey() (ed25519.PrivateKey, string, error) {
	_, key, keyErr := ed25519.GenerateKey(nil)
	der, derErr := x509.MarshalPKCS8PrivateKey(key)

	err := errors.Join(keyErr, derErr)
	if err != nil {
		return nil, "", fmt.Errorf("make key: %w", err)
	}

	block := &pem.Block{Type: "PRIVATE KEY", Headers: nil, Bytes: der}

	return key, string(pem.EncodeToMemory(block)), nil
}

// handOver writes the new private keys of the root file at path. A root whose
// keys are lost is of no use, so it is removed when they can't be written.
func handOver(stdout io.Writer, path string, keys map[string]string) error {
	err := json.NewEncoder(stdout).Encode(keys)
	if err != nil {
		return fmt.Errorf("write keys: %w", errors.Join(err, os.Remove(path)))
	}

	return nil
}

func runRenewRoot(list rootSigner, opts renew.Options) error {
	var (
		online ed25519.PrivateKey
		text   string
		err    error
	)

	if opts.ReplaceOnlineKey {
		if !opts.Pipe {
			return errNotPipe
		}

		online, text, err = newKey()
		if err != nil {
			return err
		}
	}

	rootKey, ok := list.ParseKey(opts.Getenv("RELEASE_ROOT_KEY"))
	if !ok {
		return errRootKey
	}

	path, err := list.RenewRoot(opts.Root, rootKey, online)
	if err != nil {
		return fmt.Errorf("renew: %w", err)
	}

	if opts.ReplaceOnlineKey {
		return handOver(opts.Stdout, path, map[string]string{"online": text})
	}

	return nil
}
