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
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	maxPatchBytes = 64 << 20
	gitAllocLimit = "256m"
)

var (
	// ErrPatchMismatch means Git rejected the patch (except for the allocation
	// limit) or it produced a different tree.
	ErrPatchMismatch = errors.New("patch doesn't match the expected tree")

	errPatchTooLarge = errors.New("patch too large")
	errPatchObjectID = errors.New("commit and tree must be full lowercase Git object IDs")
	objectID         = regexp.MustCompile("^(" + objectIDPattern + ")$")
)

// VerifyPatch checks that applying patch to commit in folder produces tree.
// It uses a temporary bare repository and checks out no files.
func VerifyPatch(ctx context.Context, folder, commit, tree string, patch []byte) error {
	if len(patch) > maxPatchBytes {
		return fmt.Errorf("%w: limit is %d bytes", errPatchTooLarge, maxPatchBytes)
	}

	if !objectID.MatchString(commit) || !objectID.MatchString(tree) {
		return errPatchObjectID
	}

	found, err := find(ctx)
	if err != nil {
		return err
	}

	head, err := found.head(ctx, folder)
	if err != nil {
		return fmt.Errorf("read the repository in %q: %w", folder, err)
	}

	if len(commit) != len(head.Commit) {
		return fmt.Errorf(
			"commit %q: %w for the repository's %s object format",
			commit,
			errPatchObjectID,
			head.Format,
		)
	}

	temp, err := os.MkdirTemp("", "afakt-patch-*")
	if err != nil {
		return fmt.Errorf("create temp folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(temp) }()

	iso, err := found.bare(ctx, temp, head)
	if err != nil {
		return err
	}

	iso = iso.with("GIT_ALLOC_LIMIT="+gitAllocLimit,
		"GIT_INDEX_FILE="+filepath.Join(temp, "index"), "GIT_ATTR_NOSYSTEM=1",
		"GIT_CONFIG_COUNT=3",
		"GIT_CONFIG_KEY_0=core.attributesFile", "GIT_CONFIG_VALUE_0="+os.DevNull,
		"GIT_CONFIG_KEY_1=core.protectHFS", "GIT_CONFIG_VALUE_1=true",
		"GIT_CONFIG_KEY_2=core.protectNTFS", "GIT_CONFIG_VALUE_2=true")

	return iso.verifyPatch(ctx, temp, commit, tree, patch)
}

func (g git) verifyPatch(ctx context.Context, temp, commit, tree string, patch []byte) error {
	_, _, err := g.run(ctx, temp, "read-tree", commit+"^{commit}")
	if err != nil {
		return err
	}

	if len(patch) != 0 {
		text, err := g.runTo(ctx, bytes.NewReader(patch), io.Discard, temp,
			"apply", "--cached", "--binary", "-")
		if err != nil {
			return classifyApplyError(text, err)
		}
	}

	out, _, err := g.run(ctx, temp, "write-tree")
	if err != nil {
		return err
	}

	if !commitAnswer.MatchString(out) {
		return fmt.Errorf("git write-tree: %.80q: %w", out, errAnswer)
	}

	if got := strings.TrimSuffix(out, "\n"); got != tree {
		return fmt.Errorf("%w: got %s, want %s", ErrPatchMismatch, got, tree)
	}

	return nil
}

func classifyApplyError(text string, err error) error {
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exit.ExitCode() <= 0 {
		return err
	}

	if strings.Contains(text, "attempting to allocate ") &&
		strings.Contains(text, " over limit ") {
		return fmt.Errorf("%w: %w", errPatchTooLarge, err)
	}

	return fmt.Errorf("%w: %w", ErrPatchMismatch, err)
}
