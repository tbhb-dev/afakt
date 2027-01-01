// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package patch

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strings"

	"golang.org/x/sys/unix"
)

// ErrBadHead is a HEAD of the workspace whose commit can't be read. A patch could
// then leave committed files out, so there's none.
var ErrBadHead = errors.New("can't read the commit that HEAD names")

var (
	errRefStorage = errors.New("refs aren't only in files")
	errBadRef     = errors.New("broken ref")
	errTooLarge   = errors.New("too large")
)

const (
	refBytes    = 4 << 10  // of HEAD or of the file of a ref
	packedBytes = 16 << 20 // of packed-refs
	symrefs     = 5        // how many refs that name a ref Git follows
)

// A ref name that's safe as a path: no part of it is empty or starts with a dot.
// So it also refuses refs/heads/.invalid, which HEAD names with reftable.
var refName = regexp.MustCompile(
	`^refs(/[^/.\x00-\x20\x7f~^:?*\[\\][^/\x00-\x20\x7f~^:?*\[\\]*)+$`,
)

// refsInFiles checks that the refs of the Git folder dot are all in its files.
func refsInFiles(dot *os.File) error {
	// With either, Git would look for refs elsewhere.
	for _, name := range []string{"reftable", "commondir"} {
		var info unix.Stat_t

		err := unix.Fstatat(int(dot.Fd()), name, &info, unix.AT_SYMLINK_NOFOLLOW)
		if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %s", errRefStorage, name)
		}
	}

	// Without refs, each branch would look like one without a commit.
	refs, err := openFolder(int(dot.Fd()), "refs")
	if err != nil {
		return err
	}

	return refs.Close()
}

// headCommit returns the ID of the commit that HEAD names in the Git folder dot,
// or "" for a branch without a commit. It reads the ref files as data, and
// follows no link. It doesn't look for the commit.
func headCommit(dot *os.File) (string, error) {
	err := refsInFiles(dot)
	if err != nil {
		return "", err
	}

	content, err := readData(dot, "HEAD", refBytes)

	for range symrefs {
		if err != nil {
			return "", err
		}

		target, symbolic := strings.CutPrefix(content, "ref:")
		if !symbolic {
			commit := strings.TrimRight(content, "\n")
			if !fullID.MatchString(commit) {
				return "", fmt.Errorf("%w: %.80q", errBadRef, commit)
			}

			return commit, nil
		}

		name := strings.TrimSpace(target)
		if !refName.MatchString(name) {
			return "", fmt.Errorf("%w: the name %.80q", errBadRef, name)
		}

		content, err = readData(dot, name, refBytes)
		if errors.Is(err, fs.ErrNotExist) {
			return packedRef(dot, name)
		}
	}

	return "", fmt.Errorf("%w: too many refs that name a ref", errBadRef)
}

// packedRef returns the ID that packed-refs has for name, or "" if it has none.
// A line that Git couldn't read makes the whole file broken.
func packedRef(dot *os.File, name string) (string, error) {
	content, err := readData(dot, "packed-refs", packedBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}

	found := ""

	for line := range strings.Lines(content) {
		line, whole := strings.CutSuffix(line, "\n")
		if whole && (strings.HasPrefix(line, "#") || strings.HasPrefix(line, "^")) {
			continue
		}

		commit, ref, _ := strings.Cut(line, " ")
		if !whole || !fullID.MatchString(commit) || !strings.HasPrefix(ref, "refs/") {
			return "", fmt.Errorf("%w: a line of packed-refs: %.80q", errBadRef, line)
		}

		if ref == name {
			found = commit
		}
	}

	return found, err
}

// readData reads a regular file of at most limit bytes below folder, without
// following a link on the way.
func readData(folder *os.File, name string, limit int64) (string, error) {
	descriptor, err := unix.Openat2(int(folder.Fd()), name, &unix.OpenHow{
		// Without O_NONBLOCK, a pipe would hold the call up.
		Flags:   unix.O_RDONLY | unix.O_NONBLOCK | unix.O_CLOEXEC,
		Mode:    0,
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		return "", fmt.Errorf("open %.80q: %w", name, err)
	}

	file := os.NewFile(uintptr(descriptor), name)
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: %.80q: %w", errBadRef, name, errors.Join(errIrregular, err))
	}

	content, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err == nil && int64(len(content)) > limit {
		err = errTooLarge
	}

	if err != nil {
		return "", fmt.Errorf("read %.80q: %w", name, err)
	}

	return string(content), nil
}
