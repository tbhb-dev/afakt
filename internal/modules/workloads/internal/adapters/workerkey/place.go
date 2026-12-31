// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerkey

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerrecord"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// errNoKey means that the place has no key, and never that it can't say.
var errNoKey = errors.New("no key")

// place is where a worker keeps its key.
type place struct {
	read   func(ctx context.Context) ([]byte, error)
	write  func(ctx context.Context, der []byte) error
	remove func(ctx context.Context) error
}

// item is the key in the system's store of secrets.
type item struct {
	store Store
	name  string
}

func (i item) read(ctx context.Context) ([]byte, error) {
	der, err := i.store.Read(ctx, i.name)
	if errors.Is(err, secrets.ErrSecretNotFound) {
		return nil, errNoKey
	}

	return der, err
}

func (i item) write(ctx context.Context, der []byte) error {
	return i.store.Write(ctx, i.name, der)
}

func (i item) remove(ctx context.Context) error { return i.store.Delete(ctx, i.name) }

// keyFile is the key in a file that only the worker's user can read.
type keyFile struct{ folder workerrecord.Folder }

const fileName = "lasting.key"

func (f keyFile) path() string { return filepath.Join(f.folder.Path, fileName) }

func (f keyFile) read(context.Context) ([]byte, error) {
	root, err := os.OpenRoot(f.folder.Path)
	if err != nil {
		return nil, err
	}

	defer func() { _ = root.Close() }()

	info, err := root.Lstat(fileName)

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

	return root.ReadFile(fileName)
}

// write leaves no file after an error, so a file that's there was stored.
func (f keyFile) write(_ context.Context, der []byte) error {
	return f.folder.Writer.Record(f.path(), der)
}

func (f keyFile) remove(context.Context) error {
	err := os.Remove(f.path())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}
