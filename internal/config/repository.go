// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

var (
	errMetadata = errors.New("invalid Git directory")
	errRedirect = errors.New("committed config must not use symlinks")
)

func (l Loader) repository(cfg *Config, root string) error {
	for {
		if filepath.Base(root) == ".git" {
			return nil
		}

		git := filepath.Join(root, ".git")

		info, err := os.Stat(git)
		if err == nil {
			return l.checkout(cfg, root, git, info)
		}

		if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("discover repository: %w", err)
		}

		parent := filepath.Dir(root)
		if parent == root {
			return nil
		}

		root = parent
	}
}

func directory(path, prefix string) (string, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- Read Git pointers from the nearest checkout.
	if prefix == "" && errors.Is(err, fs.ErrNotExist) {
		return filepath.Dir(path), nil
	}

	if err != nil {
		return "", fmt.Errorf("read Git metadata: %w", err)
	}

	name, ok := strings.CutPrefix(strings.TrimSpace(string(data)), prefix)
	if !ok || name == "" {
		return "", fmt.Errorf("%s: %w", path, errMetadata)
	}

	if !filepath.IsAbs(name) {
		name = filepath.Join(filepath.Dir(path), name)
	}

	info, err := os.Stat(name) // #nosec G703 -- Linked worktrees can point outside the checkout.
	if err != nil {
		return "", fmt.Errorf("resolve Git metadata: %w", err)
	}

	if !info.IsDir() {
		return "", fmt.Errorf("%s: %w", name, errMetadata)
	}

	return name, nil
}

func (l Loader) checkout(cfg *Config, root, git string, info fs.FileInfo) error {
	if !info.IsDir() {
		dir, err := directory(git, "gitdir: ")
		if err != nil {
			return err
		}

		git = dir
	}

	common, err := directory(filepath.Join(git, "commondir"), "")
	if err != nil {
		return err
	}

	dir := filepath.Join(root, ".afakt")

	committed := filepath.Join(dir, "config.toml")

	err = checkLinks(dir, committed)
	if err != nil {
		return err
	}

	for _, path := range []string{
		committed,
		filepath.Join(common, "afakt", "config.toml"),
		filepath.Join(git, "afakt", "config.worktree.toml"),
	} {
		err := l.read(cfg, path, "repository", path == committed)
		if err != nil {
			return err
		}
	}

	return nil
}

func checkLinks(dir, committed string) error {
	for _, path := range []string{dir, committed} {
		entry, statErr := os.Lstat(path)
		if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
			return fmt.Errorf("inspect config: %w", statErr)
		}

		if statErr == nil && entry.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s: %w", path, errRedirect)
		}

		// Windows says that a file below a file isn't there, so look at the folder.
		if statErr == nil && path == dir && !entry.IsDir() {
			return fmt.Errorf("inspect config: %s: %w", path, syscall.ENOTDIR)
		}
	}

	return nil
}
