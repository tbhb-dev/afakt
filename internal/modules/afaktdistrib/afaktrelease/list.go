// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktrelease

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktrelease/list/publish"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/cli/afaktrelease/list/renew"
	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
)

// It carries no part of its input, which is the key.
var errListKey = errors.New(
	"RELEASE_LIST_KEY is not one Ed25519 private key in a PKCS #8 PEM block",
)

type listSigner interface {
	ParseKey(text string) (ed25519.PrivateKey, bool)
	Publish(
		dir string, root []byte, key ed25519.PrivateKey, next release.Release,
	) (bool, []error, error)
	Renew(dir string, root, previous []byte, key ed25519.PrivateKey) (bool, []error, error)
}

func signing(
	list listSigner, getenv func(string) string, root string,
) (ed25519.PrivateKey, []byte, error) {
	key, ok := list.ParseKey(getenv("RELEASE_LIST_KEY"))
	if !ok {
		return nil, nil, errListKey
	}

	rootData, err := os.ReadFile(filepath.Clean(root))
	if err != nil {
		return nil, nil, fmt.Errorf("read root: %w", err)
	}

	return key, rootData, nil
}

func runRenew(list listSigner, opts renew.Options) error {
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

func runPublish(list listSigner, opts publish.Options) error {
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
