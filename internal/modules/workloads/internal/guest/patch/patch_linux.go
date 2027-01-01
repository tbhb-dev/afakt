// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package patch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/platform/capture"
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

var errIrregular = errors.New("not a regular file")

var fullID = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// Source is a workspace to make patches of. Git is the one on the PATH of the
// caller, which in the guest is the guest's own and never one of the image.
type Source struct {
	Workspace string // The folder with the agent's files and .git.
	Scratch   string // Where the temporary Git folder goes. No container has it.
}

// Left is what a patch leaves out.
type Left struct {
	Nested  []string // The sorted folders of the repositories that from lacks.
	Ignored int      // The number of new files that a .gitignore excludes.
}

// Write writes the patch from the commit from to the files of the workspace, and
// returns what isn't in it. When ctx ends, Git gets TERM, and KILL 5 seconds
// later. A Write of out has to return then too. After an error, what out has is
// no whole patch.
//
// No program of the agent may run meanwhile. It could swap a file for a link, and
// root would then read a file from outside the workspace into the patch.
func (s Source) Write(ctx context.Context, from string, out io.Writer) (_ Left, err error) {
	var left Left

	if !fullID.MatchString(from) {
		return left, fmt.Errorf("%w: %.80q", ErrBadFrom, from)
	}

	dot, err := openFolder(unix.AT_FDCWD, filepath.Join(s.Workspace, ".git"))
	if err != nil {
		return left, fmt.Errorf("%w: %w", ErrBadHead, err)
	}

	defer func() { _ = dot.Close() }()

	objects, err := openFolder(int(dot.Fd()), "objects")
	if err != nil {
		return left, fmt.Errorf("%w: %w", ErrBadFrom, err)
	}

	defer func() { _ = objects.Close() }()

	folder, err := os.MkdirTemp(s.Scratch, "diff-*")
	if err != nil {
		return left, fmt.Errorf("temporary Git folder: %w", err)
	}

	defer func() { err = errors.Join(err, os.RemoveAll(folder)) }()

	git := repository{s, folder, objects}

	err = git.borrow(ctx, len(from))
	if err != nil {
		return left, err
	}

	err = git.commit(ctx, from, ErrBadFrom)
	if err != nil {
		return left, err
	}

	_, err = git.head(ctx, dot, from)
	if err != nil {
		return left, err
	}

	left, err = git.stage(ctx, from)
	if err != nil {
		return left, err
	}

	return left, git.run(ctx, "", out, "diff", "--cached", "--ignore-submodules=none", "--binary",
		"--no-ext-diff", "--no-textconv", from)
}

// openFolder opens a folder below the one with the descriptor parent. The agent
// owns .git and all in it, and Git would follow a link there as root, so each has
// to be a real folder.
func openFolder(parent int, name string) (*os.File, error) {
	const flags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC

	folder, err := unix.Openat(parent, name, flags, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", filepath.Base(name), err)
	}

	return os.NewFile(uintptr(folder), name), nil
}

// repository is the temporary Git folder of one patch.
type repository struct {
	Source

	folder  string
	objects *os.File // of the workspace, which Git inherits as descriptor 3
}

// borrow makes the folder a repository that reads the objects of the workspace.
// It links the folders with objects, and not objects/info, so that Git never
// reads the alternates that the agent's object store names. Git would follow a
// link in those folders too, so they may only have regular files.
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
			err = errors.Join(r.regular(entry.Name()),
				os.Symlink(borrowed+entry.Name(), filepath.Join(store, entry.Name())))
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

// regular checks that a folder of objects has nothing but regular files.
func (r repository) regular(name string) error {
	folder, err := openFolder(int(r.objects.Fd()), name)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBadFrom, err)
	}

	defer func() { _ = folder.Close() }()

	entries, err := folder.ReadDir(-1)
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%w: %w: %q in %s", ErrBadFrom, errIrregular, entry.Name(), name)
		}
	}

	return err
}

// commit checks that object is a commit in the borrowed objects, and returns bad
// if it isn't.
func (r repository) commit(ctx context.Context, object string, bad error) error {
	kind, err := r.output(ctx, "cat-file", "-t", object)

	switch {
	case err != nil && ctx.Err() != nil: // It says nothing about the commit.
		return err
	case err != nil || kind != "commit\n":
		return fmt.Errorf("%w: %s", bad, object)
	}

	return nil
}

// head returns the commit whose files are the committed ones: the one that HEAD
// names, or from on a branch without a commit.
func (r repository) head(ctx context.Context, dot *os.File, from string) (string, error) {
	named, err := headCommit(dot)

	switch {
	case err != nil:
		return "", fmt.Errorf("%w: %w", ErrBadHead, err)
	case named == "" || named == from:
		return from, nil
	case len(named) != len(from): // Git would take a shorter one for an abbreviation.
		return "", fmt.Errorf("%w: %s", ErrBadHead, named)
	}

	return named, r.commit(ctx, named, ErrBadHead)
}

// stage puts the files of the workspace into the temporary index, and returns
// what stays out. In a folder where the index has a repository, git add would
// start git status with that folder's settings, so those entries go first.
// Repositories that from doesn't have stay out.
func (r repository) stage(ctx context.Context, from string) (Left, error) {
	var left Left

	err := r.run(ctx, "", nil, "read-tree", from)
	if err != nil {
		return left, err
	}

	submodules, err := r.gitlinks(ctx)
	if err != nil {
		return left, err
	}

	err = r.remove(ctx, slices.Collect(maps.Keys(submodules)))
	if err != nil {
		return left, err
	}

	left.Nested, err = r.nested(ctx, submodules)
	if err != nil {
		return left, err
	}

	var excluded strings.Builder
	for _, name := range left.Nested {
		excluded.WriteString(":(exclude,literal)" + name + "/\x00")
	}

	err = r.run(ctx, excluded.String(), nil,
		"add", "--all", "--pathspec-from-file=-", "--pathspec-file-nul")
	if err != nil {
		return left, err
	}

	// A repository that took the place of a tracked file is in the index now.
	found, err := r.gitlinks(ctx)
	if err != nil {
		return left, err
	}

	maps.DeleteFunc(found, func(name, _ string) bool { return submodules[name] != "" })

	replaced := slices.Collect(maps.Keys(found))
	left.Nested = slices.Sorted(slices.Values(slices.Concat(left.Nested, replaced)))

	err = r.remove(ctx, replaced)
	if err != nil {
		return left, err
	}

	err = r.restore(ctx, submodules)
	if err != nil {
		return left, err
	}

	var ignored names

	err = r.run(ctx, "", &ignored, "ls-files", "-z", "--others", "--ignored", "--exclude-standard")
	left.Ignored = int(ignored)

	return left, err
}

// names counts the names in the output of a command with -z.
type names int

func (n *names) Write(output []byte) (int, error) {
	*n += names(bytes.Count(output, []byte{0}))

	return len(output), nil
}

// nested returns the folder of each nested repository that isn't a submodule.
// git add fails on one without a commit, so none may get there.
func (r repository) nested(ctx context.Context, submodules map[string]string) ([]string, error) {
	others, err := r.output(ctx, "ls-files", "-z", "--others", "--exclude-standard")

	var folders []string

	for name := range strings.SplitSeq(others, "\x00") {
		folder, isFolder := strings.CutSuffix(name, "/")
		if isFolder && submodules[folder] == "" {
			folders = append(folders, folder)
		}
	}

	return folders, err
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

// remove takes the entries with these names out of the index.
func (r repository) remove(ctx context.Context, entries []string) error {
	if len(entries) == 0 {
		return nil
	}

	return r.run(ctx, strings.Join(entries, "\x00")+"\x00", nil,
		"update-index", "-z", "--force-remove", "--stdin")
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

	if entries.Len() == 0 {
		return nil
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
