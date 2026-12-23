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
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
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

// Main runs release-root and returns its process status.
func Main(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	cmd := root.NewCmdRoot(factory.Factory{
		Stdout: stdout, Stderr: stderr, Getenv: getenv,
		Pipe: isPipe(stdout),
	}, runCreate, runRenew)
	cmd.SetArgs(args)

	var plain cmdutil.OutputMode // The zero mode reports errors as plain text.

	return cmdutil.Exit(cmd.Execute(), stderr, plain)
}

// A pipe leaves no copy of the keys behind, unlike a file or a terminal, and
// /dev/null and a closed output would lose them.
func isPipe(stdout io.Writer) bool {
	file, ok := stdout.(*os.File)
	if !ok {
		return false
	}

	info, err := file.Stat()

	return err == nil && info != nil && info.Mode()&fs.ModeNamedPipe != 0
}

func runCreate(opts create.Options) error {
	if !opts.Pipe {
		return errNotPipe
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

	err := releaselist.CreateRoot(opts.Root, keys["root"], keys["online"], time.Now())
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

	err := releaselist.RenewRoot(opts.Root, rootKey, time.Now())
	if err != nil {
		return fmt.Errorf("renew: %w", err)
	}

	return nil
}
