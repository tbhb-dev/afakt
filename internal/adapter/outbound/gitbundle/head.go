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

var (
	errNoCommit  = errors.New("there's no commit yet: make one first")
	errNotCommit = errors.New("the repository has no commit with this whole ID")
)

// The errortype analyzer needs this to know how exec.ExitError is used.
var _ error = (*exec.ExitError)(nil)

// The two answers that head accepts. A folder with a line break in its name,
// which Git prints as it is, doesn't match.
var (
	commitAnswer = regexp.MustCompile("^([0-9a-f]{40}|[0-9a-f]{64})\n$")
	folderAnswer = regexp.MustCompile("^(sha1|sha256)\n([^\r\n]+)\n$")
)

// Head is the commit of a repository that a copy gets.
type Head struct {
	Commit  string // 40 or 64 lowercase hex digits.
	Format  string // The repository's object format: sha1 or sha256.
	Objects string // The absolute path of the folder with the repository's objects.
}

// head reads which commit is checked out in the repository that folder is in, or looks
// for the one that the caller names. Only a named commit gets opened. head changes
// nothing, and runs only rev-parse. Other commands, such as status, start the programs
// that the repository's settings name. Git's check of the repository's owner stays on.
func (g git) head(ctx context.Context, folder, named string) (Head, error) {
	commit, err := g.commit(ctx, folder, named)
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

// commit returns the ID as Git prints it, with a line break.
func (g git) commit(ctx context.Context, folder, named string) (string, error) {
	wanted, missing := "HEAD", errNoCommit

	if named != "" {
		// Before Git sees it, because Git takes other text as an option or a search.
		if !commitAnswer.MatchString(named + "\n") {
			return "", errNotCommit
		}

		wanted, missing = named+"^{commit}", errNotCommit
	}

	// Once, so that a checkout meanwhile can't give two commits.
	commit, text, err := g.run(ctx, folder, "rev-parse", "--verify", "-q", wanted)

	exit, exited := errors.AsType[*exec.ExitError](err)
	if exited && exit.ExitCode() == 1 && text == "" {
		err = missing
	}

	// Git finds a tag's commit, and one by the start of its ID.
	if err == nil && named != "" && commit != named+"\n" {
		err = errNotCommit
	}

	return commit, err
}
