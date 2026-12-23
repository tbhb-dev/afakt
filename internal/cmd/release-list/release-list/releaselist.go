// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releaselist runs the release-list command line.
package releaselist

import (
	"bytes"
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

	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
	"go.tbhb.dev/afakt/internal/cmd/release-list/factory"
	"go.tbhb.dev/afakt/internal/cmd/release-list/publish"
	"go.tbhb.dev/afakt/internal/cmd/release-list/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// It carries no part of its input, which is the key.
var errKey = errors.New("RELEASE_LIST_KEY is not one Ed25519 private key in a PKCS #8 PEM block")

// Main runs release-list and returns its process status.
func Main(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	cmd := root.NewCmdRoot(factory.Factory{Stdout: stdout, Stderr: stderr, Getenv: getenv}, run)
	cmd.SetArgs(args)

	var plain cmdutil.OutputMode // The zero mode reports errors as plain text.

	return cmdutil.Exit(cmd.Execute(), stderr, plain)
}

func run(opts publish.Options) error {
	key, err := parseKey(opts.Getenv("RELEASE_LIST_KEY"))
	if err != nil {
		return err
	}

	rootData, err := os.ReadFile(filepath.Clean(opts.Root))
	if err != nil {
		return fmt.Errorf("read root: %w", err)
	}

	release, err := readRelease(opts.Release)
	if err != nil {
		return err
	}

	added, err := releaselist.Publish(opts.Dir, rootData, key, release, time.Now())
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}

	line := map[bool]string{true: "added %q to the list\n", false: "the list already had %q\n"}[added]

	_, err = fmt.Fprintf(opts.Stdout, line, release.Version)
	if err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return nil
}

func parseKey(text string) (ed25519.PrivateKey, error) {
	block, rest := pem.Decode([]byte(text))
	if block == nil || block.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errKey
	}

	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)

	key, ok := parsed.(ed25519.PrivateKey)
	if err != nil || !ok {
		return nil, errKey
	}

	return key, nil
}

func readRelease(path string) (releaselist.Release, error) {
	var release releaselist.Release

	data, err := os.ReadFile(filepath.Clean(path))
	if err == nil {
		err = json.Unmarshal(data, new(any)) // Refuses anything after the value.
	}

	if err == nil {
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		err = decoder.Decode(&release)
	}

	if err != nil {
		return release, fmt.Errorf("read release: %w", err)
	}

	return release, nil
}
