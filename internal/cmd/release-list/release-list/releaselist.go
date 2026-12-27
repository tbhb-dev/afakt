// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releaselist runs the release-list command line.
package releaselist

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/bootstrap/releasesigner"
	"go.tbhb.dev/afakt/internal/cmd/release-list/factory"
	"go.tbhb.dev/afakt/internal/cmd/release-list/publish"
	"go.tbhb.dev/afakt/internal/cmd/release-list/renew"
	"go.tbhb.dev/afakt/internal/cmd/release-list/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/release"
)

// It carries no part of its input, which is the key.
var errKey = errors.New("RELEASE_LIST_KEY is not one Ed25519 private key in a PKCS #8 PEM block")

// signer signs the list in a folder.
type signer interface {
	ParseKey(text string) (ed25519.PrivateKey, bool)
	Publish(
		dir string, root []byte, key ed25519.PrivateKey, next release.Release,
	) (bool, []error, error)
	Renew(dir string, root, previous []byte, key ed25519.PrivateKey) (bool, []error, error)
}

// Main runs release-list and returns its process status.
func Main(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	list := releasesigner.New()
	cmd := root.NewCmdRoot(factory.Factory{Stdout: stdout, Stderr: stderr, Getenv: getenv},
		func(opts publish.Options) error { return runPublish(list, opts) },
		func(opts renew.Options) error { return runRenew(list, opts) })
	cmd.SetArgs(args)

	var plain cmdutil.OutputMode // The zero mode reports errors as plain text.

	return cmdutil.Exit(cmd.Execute(), stderr, plain)
}

// signing reads the online key and the root file.
func signing(
	list signer, getenv func(string) string, root string,
) (ed25519.PrivateKey, []byte, error) {
	key, ok := list.ParseKey(getenv("RELEASE_LIST_KEY"))
	if !ok {
		return nil, nil, errKey
	}

	rootData, err := os.ReadFile(filepath.Clean(root))
	if err != nil {
		return nil, nil, fmt.Errorf("read root: %w", err)
	}

	return key, rootData, nil
}

func runRenew(list signer, opts renew.Options) error {
	key, rootData, err := signing(list, opts.Getenv, opts.Root)
	if err != nil {
		return err
	}

	var previous []byte

	if opts.PreviousRoot != "" {
		previous, err = os.ReadFile(filepath.Clean(opts.PreviousRoot))
		if err != nil {
			return fmt.Errorf("read previous root: %w", err)
		}
	}

	all, left, err := list.Renew(opts.Dir, rootData, previous, key)
	if err != nil {
		return fmt.Errorf("renew: %w", err)
	}

	signed := map[bool]string{true: "dev, targets, snapshot and timestamp", false: "timestamp"}

	return report(opts.Stdout, opts.Stderr, "signed "+signed[all]+"\n", left)
}

// report writes the result, and a warning for each file that stayed.
func report(stdout, stderr io.Writer, line string, left []error) error {
	for _, reason := range left {
		_, _ = fmt.Fprintf(stderr, "warning: %v\n", reason) // The list is signed all the same.
	}

	_, err := io.WriteString(stdout, line)
	if err != nil {
		return fmt.Errorf("write result: %w", err)
	}

	return nil
}

func runPublish(list signer, opts publish.Options) error {
	key, rootData, err := signing(list, opts.Getenv, opts.Root)
	if err != nil {
		return err
	}

	next, err := readRelease(opts.Release)
	if err != nil {
		return err
	}

	added, left, err := list.Publish(opts.Dir, rootData, key, next)
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}

	line := map[bool]string{true: "added %q to the list\n", false: "the list already had %q\n"}[added]

	return report(opts.Stdout, opts.Stderr, fmt.Sprintf(line, next.Version), left)
}

func readRelease(path string) (release.Release, error) {
	var listed release.Release

	data, err := os.ReadFile(filepath.Clean(path))
	if err == nil {
		err = json.Unmarshal(data, new(any)) // Refuses anything after the value.
	}

	if err == nil {
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		err = decoder.Decode(&listed)
	}

	if err != nil {
		return listed, fmt.Errorf("read release: %w", err)
	}

	return listed, nil
}
