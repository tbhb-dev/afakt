// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releaseroot runs the release-root command line. It writes private keys
// to standard output alone, and uses neither the network nor another program.
package releaseroot

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"go.tbhb.dev/afakt/internal/bootstrap/releasesigner"
	"go.tbhb.dev/afakt/internal/cmd/release-root/create"
	"go.tbhb.dev/afakt/internal/cmd/release-root/factory"
	"go.tbhb.dev/afakt/internal/cmd/release-root/renew"
	"go.tbhb.dev/afakt/internal/cmd/release-root/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

var (
	errNotPipe = errors.New("standard output is not a pipe: pipe the private keys into their store")
	// It carries no part of its input, which is the key.
	errKey = errors.New("RELEASE_ROOT_KEY is not one Ed25519 private key in a PKCS #8 PEM block")
)

// signer signs a root file and writes it.
type signer interface {
	ParseKey(text string) (ed25519.PrivateKey, bool)
	CreateRoot(path string, rootKey, online ed25519.PrivateKey) error
	RenewRoot(current string, rootKey, online ed25519.PrivateKey) (string, error)
}

// Main runs release-root and returns its process status.
func Main(args []string, stdout *os.File, stderr io.Writer, getenv func(string) string) int {
	// A pipe leaves no copy of the keys behind, unlike a file or a terminal, and
	// /dev/null and a closed output would lose them.
	info, err := stdout.Stat()
	list := releasesigner.New()
	cmd := root.NewCmdRoot(factory.Factory{
		Stdout: stdout, Stderr: stderr, Getenv: getenv,
		Pipe: err == nil && info != nil && info.Mode()&fs.ModeNamedPipe != 0,
	},
		func(opts create.Options) error { return runCreate(list, opts) },
		func(opts renew.Options) error { return runRenew(list, opts) })
	cmd.SetArgs(args)

	var plain cmdutil.OutputMode // The zero mode reports errors as plain text.

	return cmdutil.Exit(cmd.Execute(), stderr, plain)
}

func runCreate(list signer, opts create.Options) error {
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

// newKey makes a key, and its PEM block for standard output.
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

func runRenew(list signer, opts renew.Options) error {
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
		return errKey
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
