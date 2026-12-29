// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package patch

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
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/support/capture"
)

const (
	killDelay  = 5 * time.Second // from TERM to KILL
	errorBytes = 256             // of Git's error text
	gitlink    = "160000 "       // the mode of a repository in an index
	borrowed   = "/proc/self/fd/3/"
	// The temporary Git folder is root's alone.
	folderMode, fileMode = 0o700, 0o600
)

// ErrBadFrom is a from that isn't the full ID of a commit in the workspace's
// objects, also when those can't be read without following a link.
var ErrBadFrom = errors.New("not a commit of the workspace")

var fullID = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// Source is a workspace to make patches of. Git is the one on the PATH of the
// caller, which in the guest is the guest's own and never one of the image.
type Source struct {
	Workspace string // The folder with the agent's files and .git.
	Scratch   string // Where the temporary Git folder goes.
}

// Write writes the patch from the commit from to the files of the workspace.
// When ctx ends, Git gets TERM, and KILL 5 seconds later. A Write of out has to
// return then too. After an error, what out has is no whole patch.
func (s Source) Write(ctx context.Context, from string, out io.Writer) (err error) {
	if !fullID.MatchString(from) {
		return fmt.Errorf("%w: %.80q", ErrBadFrom, from)
	}

	objects, err := openObjects(s.Workspace)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBadFrom, err)
	}

	defer func() { _ = objects.Close() }()

	folder, err := os.MkdirTemp(s.Scratch, "diff-*")
	if err != nil {
		return fmt.Errorf("temporary Git folder: %w", err)
	}

	defer func() { err = errors.Join(err, os.RemoveAll(folder)) }()

	git := repository{s, folder, objects}

	err = git.borrow(ctx, len(from))
	if err != nil {
		return err
	}

	kind, err := git.output(ctx, "cat-file", "-t", from)
	if ctx.Err() == nil && (err != nil || kind != "commit\n") {
		return fmt.Errorf("%w: %s", ErrBadFrom, from)
	}

	err = git.stage(ctx, from)
	if err != nil {
		return err
	}

	return git.run(ctx, "", out, "diff", "--cached", "--ignore-submodules=none", "--binary",
		"--no-ext-diff", "--no-textconv", from)
}

// openObjects opens the object folder of a workspace. The agent owns .git and
// .git/objects, and Git would follow a link there as root, so both have to be
// real folders.
func openObjects(workspace string) (*os.File, error) {
	const flags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC

	folder, err := unix.Open(filepath.Join(workspace, ".git"), flags, 0)
	if err != nil {
		return nil, fmt.Errorf("open .git: %w", err)
	}

	defer func() { _ = unix.Close(folder) }()

	objects, err := unix.Openat(folder, "objects", flags, 0)
	if err != nil {
		return nil, fmt.Errorf("open .git/objects: %w", err)
	}

	return os.NewFile(uintptr(objects), "objects"), nil
}

// repository is the temporary Git folder of one patch.
type repository struct {
	Source

	folder  string
	objects *os.File // of the workspace, which Git inherits as descriptor 3
}

// borrow makes the folder a repository that reads the objects of the workspace.
// It links the folders with objects, and not objects/info, so that Git never
// reads the alternates that the agent's object store names.
func (r repository) borrow(ctx context.Context, idLength int) error {
	format := "sha1"
	if idLength != len("0000000000000000000000000000000000000000") {
		format = "sha256"
	}

	err := r.run(ctx, "", nil, "init", "--quiet", "--template=", "--object-format="+format)
	if err != nil {
		return err
	}

	entries, err := r.objects.ReadDir(-1)
	if err != nil {
		return fmt.Errorf("list the objects: %w", err)
	}

	store := filepath.Join(r.folder, "borrowed")
	err = os.Mkdir(store, folderMode)

	for _, entry := range entries {
		if err == nil && entry.IsDir() && entry.Name() != "info" {
			err = os.Symlink(borrowed+entry.Name(), filepath.Join(store, entry.Name()))
		}
	}

	if err == nil {
		err = os.WriteFile(filepath.Join(r.folder, "objects", "info", "alternates"),
			[]byte(store+"\n"), fileMode)
	}

	if err != nil {
		return fmt.Errorf("borrow the objects: %w", err)
	}

	return nil
}

// stage puts the files of the workspace into the temporary index. In a folder
// where the index has a repository, git add would start git status with that
// folder's settings, so those entries go first. Repositories that from doesn't
// have stay out.
func (r repository) stage(ctx context.Context, from string) error {
	err := r.run(ctx, "", nil, "read-tree", from)
	if err != nil {
		return err
	}

	submodules, err := r.gitlinks(ctx)
	if err != nil {
		return err
	}

	err = r.remove(ctx, submodules, nil)
	if err != nil {
		return err
	}

	excluded, err := r.nested(ctx, submodules)
	if err != nil {
		return err
	}

	err = r.run(ctx, excluded, nil,
		"add", "--all", "--pathspec-from-file=-", "--pathspec-file-nul")
	if err != nil {
		return err
	}

	// A repository that took the place of a tracked file is in the index now.
	found, err := r.gitlinks(ctx)
	if err == nil {
		err = r.remove(ctx, found, submodules)
	}

	if err != nil {
		return err
	}

	return r.restore(ctx, submodules)
}

// nested returns the pathspecs that leave out each nested repository, but for
// the submodules. git add fails on one without a commit, so none gets there.
func (r repository) nested(ctx context.Context, submodules map[string]string) (string, error) {
	others, err := r.output(ctx, "ls-files", "-z", "--others", "--exclude-standard")

	var excluded strings.Builder

	for name := range strings.SplitSeq(others, "\x00") {
		folder, isFolder := strings.CutSuffix(name, "/")
		if isFolder && submodules[folder] == "" {
			excluded.WriteString(":(exclude,literal)" + name + "\x00")
		}
	}

	return excluded.String(), err
}

// gitlinks returns the entries of the index that are repositories, by path.
func (r repository) gitlinks(ctx context.Context) (map[string]string, error) {
	listed, err := r.output(ctx, "ls-files", "-z", "--stage")
	found := map[string]string{}

	for entry := range strings.SplitSeq(listed, "\x00") {
		_, name, _ := strings.Cut(entry, "\t")
		if strings.HasPrefix(entry, gitlink) {
			found[name] = entry
		}
	}

	return found, err
}

// remove takes the entries out of the index, but for those in kept.
func (r repository) remove(ctx context.Context, entries, kept map[string]string) error {
	var names strings.Builder

	for name := range entries {
		if kept[name] == "" {
			names.WriteString(name + "\x00")
		}
	}

	return r.run(ctx, names.String(), nil, "update-index", "-z", "--force-remove", "--stdin")
}

// restore puts back each submodule whose folder git add found nothing in, such
// as the empty one of a copy.
func (r repository) restore(ctx context.Context, submodules map[string]string) error {
	var entries strings.Builder

	for name, entry := range submodules {
		staged, err := r.output(ctx, "ls-files", "-z", "--", ":(literal)"+name)
		if err != nil {
			return err
		}

		if staged == "" && realFolder(r.Workspace, name) {
			entries.WriteString(entry + "\x00")
		}
	}

	return r.run(ctx, entries.String(), nil, "update-index", "-z", "--index-info")
}

// realFolder says whether name is a folder below root, without a link on the way.
func realFolder(root, name string) bool {
	for part := range strings.SplitSeq(name, "/") {
		root = filepath.Join(root, part)

		info, err := os.Lstat(root)
		if err != nil || !info.IsDir() {
			return false
		}
	}

	return true
}

// output is run for a command without input, and returns what it wrote.
func (r repository) output(ctx context.Context, name string, args ...string) (string, error) {
	var out bytes.Buffer

	err := r.run(ctx, "", &out, name, args...)

	return out.String(), err
}

// run runs Git with no settings but its own: none of the workspace's Git folder,
// of a home folder, of the system, or of the environment.
func (r repository) run(
	ctx context.Context, input string, out io.Writer, name string, args ...string,
) error {
	var stderr bytes.Buffer

	// Each argument goes to Git as it is, without a shell.
	command := exec.CommandContext(ctx, "git",
		"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false")
	command.Args = append(append(command.Args, name), args...)
	command.Dir = r.Workspace
	command.Env = []string{
		"GIT_DIR=" + r.folder, "GIT_WORK_TREE=" + r.Workspace, "HOME=" + r.folder,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_ATTR_NOSYSTEM=1",
		"GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=", "LC_ALL=C",
	}
	command.ExtraFiles = []*os.File{r.objects}
	command.Stdin, command.Stdout = strings.NewReader(input), out
	command.Stderr = capture.Limit(&stderr, errorBytes)
	command.Cancel = func() error { return command.Process.Signal(unix.SIGTERM) }
	command.WaitDelay = killDelay

	err := command.Run()

	if ctx.Err() != nil {
		return fmt.Errorf("git %s: %w", name, ctx.Err())
	}

	if err != nil {
		return fmt.Errorf("git %s: %q: %w", name, stderr.String(), err)
	}

	return nil
}
