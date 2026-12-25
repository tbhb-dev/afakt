// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitbundle

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

var (
	errNoCommit  = errors.New("there's no commit yet: make one first")
	errLineBreak = errors.New("the folder with its objects has a line break in its name")
	errAnswer    = errors.New("unexpected answer from Git")
)

var _ error = (*exec.ExitError)(nil) // errors.AsType matches the pointer.

// The length of an object's name in each format.
const sha1Digits, sha256Digits = 40, 64

// Head is the checked-out commit of a repository.
type Head struct {
	Commit  string // 40 or 64 lowercase hex digits.
	Format  string // The repository's object format: sha1 or sha256.
	Objects string // The absolute path of the folder with the repository's objects.
}

// ReadHead reads which commit is checked out in the repository that folder is
// in. It opens no object, changes nothing, and starts no program that the
// repository names. Git's check of the repository's owner stays on.
func ReadHead(ctx context.Context, folder string) (Head, error) {
	found, err := find(ctx)
	if err != nil {
		return Head{}, err
	}

	head, err := found.head(ctx, folder)
	if err != nil {
		return Head{}, fmt.Errorf("read the repository in %q: %w", folder, err)
	}

	return head, nil
}

// head runs only rev-parse in folder, here and in commit. Other commands, such
// as status, start the programs that the repository's settings name.
func (g git) head(ctx context.Context, folder string) (Head, error) {
	// Once, so that a checkout meanwhile can't give two answers.
	commit, err := g.commit(ctx, folder)
	if err != nil {
		return Head{}, err
	}

	out, _, err := g.run(ctx, folder,
		"rev-parse", "--path-format=absolute", "--show-object-format", "--git-path", "objects")
	if err != nil {
		return Head{}, err
	}

	format, objects, _ := strings.Cut(strings.TrimSuffix(out, "\n"), "\n")
	if strings.ContainsAny(objects, "\r\n") {
		return Head{}, fmt.Errorf("%q: %w", objects, errLineBreak)
	}

	digits := map[string]int{"sha1": sha1Digits, "sha256": sha256Digits}[format]
	if digits == 0 || len(commit) != digits || strings.Trim(commit, "0123456789abcdef") != "" ||
		!filepath.IsAbs(objects) {
		return Head{}, fmt.Errorf(
			"commit %q, format %q, folder %q: %w", commit, format, objects, errAnswer,
		)
	}

	return Head{Commit: commit, Format: format, Objects: objects}, nil
}

// commit returns the name of the commit that HEAD stands for.
func (g git) commit(ctx context.Context, folder string) (string, error) {
	out, text, err := g.run(ctx, folder, "rev-parse", "--verify", "-q", "HEAD")

	exit, exited := errors.AsType[*exec.ExitError](err)
	if exited && exit.ExitCode() == 1 && text == "" {
		return "", errNoCommit
	}

	return strings.TrimSuffix(out, "\n"), err
}
