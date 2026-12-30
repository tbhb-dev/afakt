// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitbundle

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	ref             = "refs/heads/copy" // The only ref in a bundle.
	submodulePrefix = "160000 "
)

var errIncomplete = errors.New("the repository is shallow or incomplete: " +
	"get the rest with 'git fetch --unshallow', or use a full clone")

// Repository reads the repositories on this computer.
type Repository struct{}

// Bundle makes a bundle of one commit of the repository in folder, with its history and
// nothing else. commit is a whole ID, or "" for the checked-out commit. The caller closes
// the bundle's file, which has no name.
func (Repository) Bundle(
	ctx context.Context, folder, commit string,
) (workload.BundleInfo, io.ReadCloser, error) {
	made, err := makeBundle(ctx, folder, commit)
	if err != nil {
		var none workload.BundleInfo

		return none, nil, err
	}

	return made.BundleInfo, made.file, nil
}

// Check says why the repository in folder can't give the commit with this whole ID.
func (Repository) Check(ctx context.Context, folder, commit string) error {
	found, err := find(ctx)
	if err != nil {
		return err
	}

	_, err = found.head(ctx, folder, commit)

	return err
}

// packed is a bundle of one commit and its history.
type packed struct {
	workload.BundleInfo

	file *os.File // At its start.
}

func makeBundle(ctx context.Context, folder, commit string) (*packed, error) {
	found, err := find(ctx)
	if err != nil {
		return nil, err
	}

	head, err := found.head(ctx, folder, commit)
	if err != nil {
		return nil, fmt.Errorf("read the repository in %q: %w", folder, err)
	}

	bundle, err := found.bundle(ctx, head, "")
	if err != nil {
		return nil, fmt.Errorf("bundle commit %s from %q: %w", head.Commit, folder, err)
	}

	return bundle, nil
}

// bundle builds a bundle of head's commit and its history inside a temporary bare
// repository under parent, keeping no settings, refs, or remotes of the source.
func (g git) bundle(ctx context.Context, head Head, parent string) (*packed, error) {
	temp, err := os.MkdirTemp(parent, "afakt-bundle-*")
	if err != nil {
		return nil, fmt.Errorf("create temp folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(temp) }()

	iso := g.with("GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)

	_, _, err = iso.run(ctx, temp, "init", "-q", "--bare", "--template=",
		"--object-format="+head.Format, "copy.git")
	if err != nil {
		return nil, err
	}

	iso.dir = filepath.Join(temp, "copy.git")

	err = os.WriteFile(filepath.Join(iso.dir, "objects", "info", "alternates"),
		[]byte(head.Objects+"\n"), 0o600) //nolint:mnd // Owner only.
	if err != nil {
		return nil, fmt.Errorf("write alternates: %w", err)
	}

	_, _, err = iso.run(ctx, temp, "update-ref", ref, head.Commit)
	if err != nil {
		return nil, err
	}

	return iso.pack(ctx, temp, head)
}

func (g git) pack(ctx context.Context, temp string, head Head) (*packed, error) {
	file, err := os.CreateTemp(temp, "bundle-*")
	if err != nil {
		return nil, fmt.Errorf("create bundle file: %w", err)
	}

	keep := false

	defer func() {
		if !keep {
			_ = file.Close()
		}
	}()

	err = os.Remove(file.Name())
	if err != nil {
		return nil, fmt.Errorf("unlink bundle file: %w", err)
	}

	_, err = g.runTo(ctx, file, temp, "bundle", "create", "-q", "-", ref)
	if err != nil {
		return nil, g.unbundled(ctx, temp, err)
	}

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat bundle: %w", err)
	}

	_, err = file.Seek(0, io.SeekStart)
	if err != nil {
		return nil, fmt.Errorf("rewind bundle: %w", err)
	}

	var subs submodules

	_, err = g.runTo(ctx, &subs, temp, "ls-tree", "-r", "-z", head.Commit)
	if err != nil {
		return nil, err
	}

	keep = true

	return &packed{
		file: file, Size: info.Size(), Source: head.Commit,
		Commit: head.Commit, Format: head.Format, Submodules: subs.paths,
	}, nil
}

// unbundled returns why a bundle failed. A shallow or partial repository lacks objects
// of the history, which a walk through it shows. Git fetches none of them.
func (g git) unbundled(ctx context.Context, temp string, failed error) error {
	_, _, err := g.run(ctx, temp, "rev-list", "--objects", "--quiet", ref)
	if err != nil && ctx.Err() == nil {
		return fmt.Errorf("%w: %w", errIncomplete, failed)
	}

	return failed
}

// submodules collects mode 160000 paths from "git ls-tree -r -z" without
// keeping the rest of the tree listing in memory.
type submodules struct {
	paths []string
	line  []byte
	skip  bool
}

func (s *submodules) Write(data []byte) (int, error) {
	for _, val := range data {
		if val == 0 {
			if !s.skip && bytes.HasPrefix(s.line, []byte(submodulePrefix)) {
				if _, path, ok := bytes.Cut(s.line, []byte{'\t'}); ok {
					s.paths = append(s.paths, string(path))
				}
			}

			s.line, s.skip = s.line[:0], false
		} else if !s.skip {
			s.line = append(s.line, val)
			s.skip = len(s.line) == len(submodulePrefix) && string(s.line) != submodulePrefix
		}
	}

	return len(data), nil
}
