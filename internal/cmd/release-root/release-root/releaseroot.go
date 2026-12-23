// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releaseroot runs the release-root command line. It writes private keys
// to standard output alone, and uses neither the network nor another program.
package releaseroot

import (
	"crypto/ed25519"
	"encoding/json"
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

	_, rootKey, rootErr := ed25519.GenerateKey(nil)
	_, online, onlineErr := ed25519.GenerateKey(nil)

	err := errors.Join(rootErr, onlineErr)
	if err != nil {
		return fmt.Errorf("make keys: %w", err)
	}

	data, err := releaselist.CreateRoot(rootKey, online, time.Now())
	if err != nil {
		return fmt.Errorf("create: %w", err)
	}

	return save(opts.Root, data, opts.Stdout,
		map[string]ed25519.PrivateKey{"root": rootKey, "online": online})
}

func runRenew(opts renew.Options) error {
	if opts.ReplaceOnlineKey && opts.Terminal {
		return errTerminal
	}

	rootKey, ok := releaselist.ParseKey(opts.Getenv("RELEASE_ROOT_KEY"))
	if !ok {
		return errKey
	}

	current, err := os.ReadFile(filepath.Clean(opts.Root))
	if err != nil {
		return fmt.Errorf("read root: %w", err)
	}

	var online ed25519.PrivateKey

	keys := map[string]ed25519.PrivateKey{}

	if opts.ReplaceOnlineKey {
		_, online, err = ed25519.GenerateKey(nil)
		if err != nil {
			return fmt.Errorf("make key: %w", err)
		}

		keys["online"] = online
	}

	data, version, err := releaselist.RenewRoot(current, rootKey, online, time.Now())
	if err != nil {
		return fmt.Errorf("renew: %w", err)
	}

	next := filepath.Join(filepath.Dir(opts.Root), fmt.Sprintf("%d.root.json", version))

	return save(next, data, opts.Stdout, keys)
}

// save writes a root file, which replaces none, and then the private keys. It
// removes the file again if the keys can't be written.
func save(path string, data []byte, stdout io.Writer, keys map[string]ed25519.PrivateKey) error {
	file, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create root file: %w", err)
	}

	_, err = file.Write(data)

	err = errors.Join(err, file.Close())
	if err == nil && len(keys) > 0 {
		err = writeKeys(stdout, keys)
	}

	if err != nil {
		return fmt.Errorf("save: %w", errors.Join(err, os.Remove(path)))
	}

	return nil
}

func writeKeys(stdout io.Writer, keys map[string]ed25519.PrivateKey) error {
	encoded := map[string]string{}

	for name, key := range keys {
		text, err := releaselist.EncodeKey(key)
		if err != nil {
			return fmt.Errorf("write keys: %w", err)
		}

		encoded[name] = text
	}

	err := json.NewEncoder(stdout).Encode(encoded)
	if err != nil {
		return fmt.Errorf("write keys: %w", err)
	}

	return nil
}
