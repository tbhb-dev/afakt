// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package keystore

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/secret"
)

// errNoKey means that the place has no key, and never that it can't say.
var errNoKey = errors.New("no key")

// Place is where a key is kept. [Item] and [File] make one.
type Place struct {
	read   func(ctx context.Context) ([]byte, error)
	write  func(ctx context.Context, der []byte) error
	remove func(ctx context.Context) error
	lost   error // Why no new key takes the place of a missing one, or nil.
}

// item is the key in the system's store of secrets.
type item struct {
	store Store
	name  string
}

func (i item) read(ctx context.Context) ([]byte, error) {
	der, err := i.store.Get(ctx, i.name)
	if errors.Is(err, secret.ErrNotFound) {
		return nil, errNoKey
	}

	return der, err
}

func (i item) write(ctx context.Context, der []byte) error {
	return i.store.Put(ctx, i.name, der)
}

func (i item) remove(ctx context.Context) error {
	err := i.store.Delete(ctx, i.name)
	if errors.Is(err, secret.ErrNotFound) {
		return nil
	}

	return err
}

// keyFile is the key in a file that only the program's user can read.
type keyFile struct {
	writer       atomicfile.Writer
	folder, name string
}

func (f keyFile) path() string { return filepath.Join(f.folder, f.name) }

func (f keyFile) read(context.Context) ([]byte, error) {
	root, err := os.OpenRoot(f.folder)
	if err != nil {
		return nil, err
	}

	defer func() { _ = root.Close() }()

	info, err := root.Lstat(f.name)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, errNoKey
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("%s isn't a regular file: %w", f.path(), fs.ErrInvalid)
	}

	// Each system says in its own way who else can read a file.
	err = files.CheckPrivateFile(f.path())
	if err != nil {
		return nil, err
	}

	return root.ReadFile(f.name)
}

// write leaves no file after an error, so a file that's there was stored.
func (f keyFile) write(_ context.Context, der []byte) error {
	return f.writer.Record(f.path(), der)
}

func (f keyFile) remove(context.Context) error {
	err := os.Remove(f.path())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}
