// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package gitsnapshot provides read-only views of repository files.
package gitsnapshot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

// Snapshot records the file names visible in a repository source at open time.
// Contents are read on demand.
type Snapshot struct {
	root    string
	objects bool
	lazy    bool
	files   map[string]string // blob OID when objects is true
}

func git(ctx context.Context, dir, input string, args ...string) ([]byte, error) {
	//nolint:gosec // Git receives a fixed operation and separate arguments.
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = slices.DeleteFunc(cmd.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, "GIT_DIR=")
	})
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1")
	cmd.Stdin = strings.NewReader(input)

	var stderr bytes.Buffer

	cmd.Stderr = &stderr
	data, err := cmd.Output()

	if ctx.Err() != nil {
		return nil, fmt.Errorf("git: %w", ctx.Err())
	}

	if err != nil {
		return nil, fmt.Errorf("git: %s: %w", strings.TrimSpace(stderr.String()), err)
	}

	return data, nil
}

func worktreeRoot(ctx context.Context, dir string) (string, error) {
	data, err := git(ctx, dir, "", "rev-parse", "--show-toplevel")

	return strings.TrimSuffix(string(data), "\n"), err
}

func resolveCommit(ctx context.Context, root, rev string) (string, error) {
	data, err := git(ctx, root, "", "rev-parse", "--verify", "--end-of-options", rev+"^{commit}")
	if err != nil {
		return "", fmt.Errorf(
			"resolve commit %q (it may be missing from this clone; fetch the commit and retry): %w",
			rev,
			err,
		)
	}

	return strings.TrimSuffix(string(data), "\n"), nil
}

func mergeBase(ctx context.Context, root, rev string) (string, error) {
	id, err := resolveCommit(ctx, root, rev)
	if err != nil {
		return "", err
	}

	data, err := git(ctx, root, "", "merge-base", "HEAD", id)
	if err != nil {
		return "", fmt.Errorf("find merge base with %q: %w", rev, err)
	}

	return strings.TrimSuffix(string(data), "\n"), nil
}

// openDir lists regular files in a directory without consulting Git.
func openDir(ctx context.Context, root string) (*Snapshot, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open directory: %w", err)
	}
	defer func() { _ = dir.Close() }()

	snapshot := &Snapshot{root: root, objects: false, lazy: false, files: make(map[string]string)}

	err = fs.WalkDir(dir.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("visit %q: %w", name, err)
		}

		if ctx.Err() != nil {
			return fmt.Errorf("visit %q: %w", name, ctx.Err())
		}

		if entry.Name() == ".git" {
			if entry.IsDir() {
				return fs.SkipDir
			}

			return nil
		}

		if entry.Type().IsRegular() {
			snapshot.files[name] = ""
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk directory %q: %w", root, err)
	}

	return snapshot, errors.Join(ctx.Err())
}

// openWorktree lists tracked and nonignored untracked files on disk.
func openWorktree(ctx context.Context, root string) (*Snapshot, error) {
	return open(
		ctx,
		root,
		kb.WorktreeView,
		"ls-files",
		"-z",
		"--cached",
		"--others",
		"--exclude-standard",
	)
}

// openIndex lists files in the index.
func openIndex(ctx context.Context, root string) (*Snapshot, error) {
	return open(ctx, root, kb.IndexView, "ls-files", "-z", "--stage")
}

// openCommit lists files at the resolved commit.
func openCommit(ctx context.Context, root, rev string) (*Snapshot, error) {
	id, err := resolveCommit(ctx, root, rev)
	if err != nil {
		return nil, err
	}

	return open(ctx, root, kb.CommitView, "ls-tree", "-rz", id)
}

func open(
	ctx context.Context,
	root string,
	kind kb.ViewKind,
	args ...string,
) (*Snapshot, error) {
	data, err := git(ctx, root, "", args...)
	if err != nil {
		return nil, err
	}

	objects := kind == kb.IndexView || kind == kb.CommitView
	snapshot := &Snapshot{
		root:    root,
		objects: objects,
		lazy:    kind == kb.WorktreeView,
		files:   make(map[string]string, bytes.Count(data, []byte{0})),
	}

	for entry := range strings.SplitSeq(string(data), "\x00") {
		if entry == "" || ctx.Err() != nil {
			break
		}

		if !objects {
			snapshot.files[entry] = ""

			continue
		}

		name, oid, ok := parseObjectEntry(entry, kind)
		if !ok {
			continue
		}

		snapshot.files[name] = oid
	}

	return snapshot, errors.Join(ctx.Err())
}

func parseObjectEntry(entry string, kind kb.ViewKind) (string, string, bool) {
	metadata, name, ok := strings.Cut(entry, "\t")
	if !ok {
		return "", "", false
	}

	const expectedParts = 3

	parts := strings.SplitN(metadata, " ", expectedParts)
	if len(parts) != expectedParts || (parts[0] != "100644" && parts[0] != "100755") {
		return "", "", false
	}

	if kind == kb.IndexView {
		return name, parts[1], parts[2] == "0"
	}

	return name, parts[2], parts[1] == "blob"
}

// Keep inspection failures so readers can report the unreadable file.
func worktreeFile(root, name string) bool {
	info, err := os.Lstat(filepath.Join(root, name))
	if err != nil {
		return !errors.Is(err, fs.ErrNotExist)
	}

	return info.Mode().IsRegular()
}

// Has reports whether name was present when the view was opened.
func (s *Snapshot) Has(ctx context.Context, name string) (bool, error) {
	_, ok := s.files[name]

	return ok && (!s.lazy || worktreeFile(s.root, name)), errors.Join(ctx.Err())
}

// List returns repository-relative names with the given literal prefix in order.
func (s *Snapshot) List(ctx context.Context, prefix string) ([]string, error) {
	var names []string

	for name := range s.files {
		if strings.HasPrefix(name, prefix) && (!s.lazy || worktreeFile(s.root, name)) {
			names = append(names, name)
		}

		if ctx.Err() != nil {
			return nil, fmt.Errorf("list files: %w", ctx.Err())
		}
	}

	slices.Sort(names)

	return names, errors.Join(ctx.Err())
}

// Read retrieves the contents of each requested repository-relative file.
func (s *Snapshot) Read(ctx context.Context, names []string) (kb.Files, error) {
	data, err := s.readAll(ctx, names)

	return kb.Files{Data: data}, err
}

func (s *Snapshot) readAll(ctx context.Context, names []string) (map[string][]byte, error) {
	if ctx.Err() != nil {
		return nil, fmt.Errorf("read files: %w", ctx.Err())
	}

	if len(names) == 0 {
		return map[string][]byte{}, nil
	}

	if !s.objects {
		return s.readWorktree(ctx, names)
	}

	var input strings.Builder

	for _, name := range names {
		if !fs.ValidPath(name) || strings.ContainsRune(name, 0) {
			return nil, fmt.Errorf("path %q: %w", name, fs.ErrInvalid)
		}

		oid, ok := s.files[name]
		if !ok {
			return nil, fmt.Errorf("read %q: %w", name, fs.ErrNotExist)
		}

		input.WriteString(oid + "\x00")
	}

	format := "--batch=%(objecttype) %(objectsize)"

	data, err := git(ctx, s.root, input.String(), "cat-file", format, "-Z")
	if err != nil {
		return nil, err
	}

	return decodeBatch(ctx, names, data)
}

func (s *Snapshot) readWorktree(ctx context.Context, names []string) (map[string][]byte, error) {
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return nil, fmt.Errorf("open worktree: %w", err)
	}
	defer func() { _ = root.Close() }()

	out := make(map[string][]byte, len(names))
	for _, name := range names {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("read files: %w", ctx.Err())
		}

		if _, ok := s.files[name]; !ok || (s.lazy && !worktreeFile(s.root, name)) {
			return nil, fmt.Errorf("read %q: %w", name, fs.ErrNotExist)
		}

		data, err := root.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("read %q: %w", name, err)
		}

		out[name] = data
	}

	return out, errors.Join(ctx.Err())
}

var errBatch = errors.New("invalid Git batch response")

func decodeBatch(ctx context.Context, names []string, data []byte) (map[string][]byte, error) {
	out := make(map[string][]byte, len(names))
	for _, name := range names {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("read Git objects: %w", ctx.Err())
		}

		header, rest, _ := bytes.Cut(data, []byte{0})
		sizeText, blob := strings.CutPrefix(string(header), "blob ")

		size, err := strconv.Atoi(sizeText)
		if !blob || err != nil || size < 0 || size >= len(rest) || rest[size] != 0 {
			return nil, fmt.Errorf("git cat-file %q: %q: %w", name, header, errBatch)
		}

		out[name], data = rest[:size:size], rest[size+1:]
	}

	if len(data) != 0 {
		return nil, fmt.Errorf("trailing output: %w", errBatch)
	}

	return out, nil
}
