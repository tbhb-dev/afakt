// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitbundle

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var errNoCommit = errors.New("there's no commit yet: make one first")

// The errortype analyzer needs this to know how exec.ExitError is used.
var _ error = (*exec.ExitError)(nil)

const objectIDPattern = "[0-9a-f]{40}|[0-9a-f]{64}"

// The two answers that head accepts. A folder with a line break in its name,
// which Git prints as it is, doesn't match.
var (
	commitAnswer = regexp.MustCompile("^(" + objectIDPattern + ")\n$")
	folderAnswer = regexp.MustCompile("^(sha1|sha256)\n([^\r\n]+)\n$")
)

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

// head runs only rev-parse in folder. Other commands, such as status, start the
// programs that the repository's settings name.
func (g git) head(ctx context.Context, folder string) (Head, error) {
	// Once, so that a checkout meanwhile can't give two commits.
	commit, text, err := g.run(ctx, folder, "rev-parse", "--verify", "-q", "HEAD")

	exit, exited := errors.AsType[*exec.ExitError](err)
	if exited && exit.ExitCode() == 1 && text == "" {
		err = errNoCommit
	}

	if err != nil {
		return Head{}, err
	}

	out, _, err := g.run(ctx, folder,
		"rev-parse", "--path-format=absolute", "--show-object-format", "--git-path", "objects")
	if err != nil {
		return Head{}, err
	}

	answer := folderAnswer.FindStringSubmatch(out)
	if !commitAnswer.MatchString(commit) || answer == nil || !filepath.IsAbs(answer[2]) {
		return Head{}, fmt.Errorf("%.80q and %.256q: %w", commit, out, errAnswer)
	}

	return Head{
		Commit:  strings.TrimSuffix(commit, "\n"),
		Format:  answer[1],
		Objects: answer[2],
	}, nil
}
