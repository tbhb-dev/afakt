// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package gitsnapshot provides read-only views of Git repository files.
package gitsnapshot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Snapshot records the file names visible in a repository source at open time.
// Worktree and index contents are read on demand.
type Snapshot struct {
	root         string
	objectPrefix string // empty for the worktree
	files        map[string]bool
}

func git(ctx context.Context, dir, input string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // Fixed Git operations, with separate arguments.
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1")
	cmd.Stdin = strings.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("git %s: %w", args[0], ctx.Err())
	}
	if err != nil {
		return nil, fmt.Errorf("git %s: %s: %w", args[0], strings.TrimSpace(stderr.String()), err)
	}
	return data, nil
}

// Root returns the worktree root, including for linked worktrees.
func Root(ctx context.Context, dir string) (string, error) {
	data, err := git(ctx, dir, "", "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(string(data), "\n"), nil
}

func resolveCommit(ctx context.Context, root, rev string) (string, error) {
	data, err := git(ctx, root, "", "rev-parse", "--verify", "--end-of-options", rev+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("resolve commit %q (it may be missing from this clone): %w", rev, err)
	}
	return strings.TrimSuffix(string(data), "\n"), nil
}

// MergeBase returns the common ancestor of HEAD and rev.
func MergeBase(ctx context.Context, root, rev string) (string, error) {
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

// OpenWorktree lists tracked and nonignored untracked files on disk.
func OpenWorktree(ctx context.Context, root string) (*Snapshot, error) {
	return open(ctx, root, "", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
}

// OpenIndex lists files in the index.
func OpenIndex(ctx context.Context, root string) (*Snapshot, error) {
	return open(ctx, root, ":0:", "ls-files", "-z", "--cached")
}

// OpenCommit lists files at the resolved commit.
func OpenCommit(ctx context.Context, root, rev string) (*Snapshot, error) {
	id, err := resolveCommit(ctx, root, rev)
	if err != nil {
		return nil, err
	}
	return open(ctx, root, id+":", "ls-tree", "-rz", "--name-only", id)
}

func open(ctx context.Context, root, prefix string, args ...string) (*Snapshot, error) {
	data, err := git(ctx, root, "", args...)
	if err != nil {
		return nil, err
	}
	s := &Snapshot{root: root, objectPrefix: prefix, files: make(map[string]bool)}
	for _, name := range strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00") {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("list files: %w", err)
		}
		if name == "" {
			continue
		}
		if prefix == "" {
			// Git may list a tracked file that has since been deleted.
			_, err := os.Lstat(filepath.Join(root, name))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("inspect %q: %w", name, err)
			}
		}
		s.files[name] = true
	}
	return s, nil
}

// Has reports whether name was present when the view was opened.
func (s *Snapshot) Has(ctx context.Context, name string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, fmt.Errorf("check file: %w", err)
	}
	return s.files[name], nil
}

// List returns repository-relative names with the given literal prefix in order.
func (s *Snapshot) List(ctx context.Context, prefix string) ([]string, error) {
	var names []string
	for name := range s.files {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("list files: %w", err)
		}
		if strings.HasPrefix(name, prefix) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}
	return names, nil
}

// ReadAll retrieves the contents of each requested repository-relative file.
func (s *Snapshot) ReadAll(ctx context.Context, names []string) (map[string][]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("read files: %w", err)
	}
	if s.objectPrefix == "" {
		return s.readWorktree(ctx, names)
	}
	var input strings.Builder
	for _, name := range names {
		if !fs.ValidPath(name) || strings.ContainsRune(name, 0) {
			return nil, fmt.Errorf("invalid repository path %q", name)
		}
		input.WriteString(s.objectPrefix + name + "\x00")
	}
	data, err := git(ctx, s.root, input.String(), "cat-file", "--batch=%(objecttype) %(objectsize)", "-Z")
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
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("read files: %w", err)
		}
		if !s.files[name] {
			return nil, fmt.Errorf("read %q: %w", name, fs.ErrNotExist)
		}
		data, err := root.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("read %q: %w", name, err)
		}
		out[name] = data
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("read files: %w", err)
	}
	return out, nil
}

func decodeBatch(ctx context.Context, names []string, data []byte) (map[string][]byte, error) {
	out := make(map[string][]byte, len(names))
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("read Git objects: %w", err)
		}
		header, rest, ok := bytes.Cut(data, []byte{0})
		fields := strings.Fields(string(header))
		if !ok || len(fields) != 2 || fields[0] != "blob" {
			return nil, fmt.Errorf("git cat-file %q: unexpected response %q", name, header)
		}
		size, err := strconv.Atoi(fields[1])
		if err != nil || size < 0 || size >= len(rest) || rest[size] != 0 {
			return nil, fmt.Errorf("git cat-file %q: invalid blob size or framing (%q)", name, header)
		}
		out[name], data = rest[:size:size], rest[size+1:]
	}
	if len(data) != 0 {
		return nil, errors.New("git cat-file: trailing batch output")
	}
	return out, nil
}

// Declares reports whether a Go file contains a declaration with the given name.
func (s *Snapshot) Declares(ctx context.Context, file, name string) (bool, error) {
	data, err := s.ReadAll(ctx, []string{file})
	if err != nil {
		return false, err
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), file, data[file], parser.SkipObjectResolution)
	if err != nil {
		return false, fmt.Errorf("parse %q: %w", file, err)
	}
	found := false
	ast.Inspect(parsed, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.FuncDecl:
			found = found || node.Name.Name == name
			return false
		case *ast.TypeSpec:
			found = found || node.Name.Name == name
			return false
		case *ast.ValueSpec:
			found = found || slices.ContainsFunc(node.Names, func(id *ast.Ident) bool { return id.Name == name })
			return false
		default:
			return !found
		}
	})
	if err := ctx.Err(); err != nil {
		return false, fmt.Errorf("inspect declarations: %w", err)
	}
	return found, nil
}
