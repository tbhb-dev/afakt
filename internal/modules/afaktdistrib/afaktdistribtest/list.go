// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktdistribtest

import (
	"crypto/ed25519"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/releaselist"
	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
)

// List is a signed release list in a folder, with its keys, so that a test can
// also damage it and sign it again.
type List struct {
	Folder       string
	RootFile     string // The newest one.
	RootKey, Key ed25519.PrivateKey
}

// at signs at one moment.
func at(now time.Time) releaselist.Signer {
	return releaselist.Signer{Now: func() time.Time { return now }}
}

// NewList makes a list without releases, whose first root file was made at made.
// Its keys are always the same.
func NewList(tb testing.TB, made time.Time) *List {
	tb.Helper()

	const private = 0o700

	folder := tb.TempDir()
	list := &List{
		Folder:   folder,
		RootFile: filepath.Join(folder, "metadata", "1.root.json"),
		RootKey:  ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)),
		Key:      ed25519.NewKeyFromSeed([]byte(strings.Repeat("k", ed25519.SeedSize))),
	}

	err := os.MkdirAll(filepath.Dir(list.RootFile), private)
	if err == nil {
		err = at(made).CreateRoot(list.RootFile, list.RootKey, list.Key)
	}

	if err != nil {
		tb.Fatal(err)
	}

	return list
}

// Publish adds listed to the list, signed at now.
func (l *List) Publish(tb testing.TB, listed release.Release, now time.Time) {
	tb.Helper()

	root, readErr := os.ReadFile(l.RootFile)
	_, _, err := at(now).Publish(l.Folder, root, l.Key, listed)

	err = errors.Join(readErr, err)
	if err != nil {
		tb.Fatal(err)
	}
}

// RenewRoot writes the next root file, made at made, with the same keys.
func (l *List) RenewRoot(tb testing.TB, made time.Time) {
	tb.Helper()

	next, err := at(made).RenewRoot(l.RootFile, l.RootKey, nil)
	if err != nil {
		tb.Fatal(err)
	}

	l.RootFile = next
}
