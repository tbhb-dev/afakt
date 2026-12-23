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
	"os"
	"path/filepath"
	"time"

	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
	"go.tbhb.dev/afakt/internal/cmd/release-root/create"
	"go.tbhb.dev/afakt/internal/cmd/release-root/factory"
	"go.tbhb.dev/afakt/internal/cmd/release-root/renew"
	"go.tbhb.dev/afakt/internal/cmd/release-root/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

var (
	errTerminal = errors.New("standard output is a terminal: pipe the private keys to their store")
	// It carries no part of its input, which is the key.
	errKey = errors.New("RELEASE_ROOT_KEY is not one Ed25519 private key in a PKCS #8 PEM block")
)

// Main runs release-root and returns its process status.
func Main(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	file, ok := stdout.(*os.File)
	cmd := root.NewCmdRoot(factory.Factory{
		Stdout: stdout, Stderr: stderr, Getenv: getenv,
		Terminal: ok && term.IsTerminal(int(file.Fd())),
	}, runCreate, runRenew)
	cmd.SetArgs(args)

	var plain cmdutil.OutputMode // The zero mode reports errors as plain text.

	return cmdutil.Exit(cmd.Execute(), stderr, plain)
}

func runCreate(opts create.Options) error {
	if opts.Terminal {
		return errTerminal
	}

	keys, encoded := map[string]ed25519.PrivateKey{}, map[string]string{}

	for _, name := range []string{"root", "online"} {
		_, key, keyErr := ed25519.GenerateKey(nil)
		der, derErr := x509.MarshalPKCS8PrivateKey(key)

		err := errors.Join(keyErr, derErr)
		if err != nil {
			return fmt.Errorf("make key: %w", err)
		}

		block := &pem.Block{Type: "PRIVATE KEY", Headers: nil, Bytes: der}
		keys[name], encoded[name] = key, string(pem.EncodeToMemory(block))
	}

	data, err := releaselist.CreateRoot(keys["root"], keys["online"], time.Now())
	if err == nil {
		err = releaselist.SaveRoot(opts.Root, data)
	}

	if err != nil {
		return fmt.Errorf("create: %w", err)
	}

	// A root whose keys are lost is of no use.
	err = json.NewEncoder(opts.Stdout).Encode(encoded)
	if err != nil {
		return fmt.Errorf("write keys: %w", errors.Join(err, os.Remove(opts.Root)))
	}

	return nil
}

func runRenew(opts renew.Options) error {
	rootKey, ok := releaselist.ParseKey(opts.Getenv("RELEASE_ROOT_KEY"))
	if !ok {
		return errKey
	}

	current, err := os.ReadFile(filepath.Clean(opts.Root))
	if err != nil {
		return fmt.Errorf("read root: %w", err)
	}

	data, version, err := releaselist.RenewRoot(current, rootKey, time.Now())
	if err == nil {
		name := fmt.Sprintf("%d.root.json", version)
		err = releaselist.SaveRoot(filepath.Join(filepath.Dir(opts.Root), name), data)
	}

	if err != nil {
		return fmt.Errorf("renew: %w", err)
	}

	return nil
}
