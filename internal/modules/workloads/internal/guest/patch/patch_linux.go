// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package patch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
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
	// What ls-tree may write for HEAD. A few small objects can name one tree
	// over and over.
	listBytes = 128 << 20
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
// The patch has each file of the commit that HEAD names, as it is on the disk, and
// each other file that no ignore rule matches. A branch without a commit counts as
// from. A committed file is still missing if Git refuses its name, if it's no
// longer a file or a link, if a link leads to it, or if it's in a folder with a
// .git that from has no file in. A submodule of from and of that commit is in the
// patch as that commit has it, if its folder has nothing to stage.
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

	head, err := git.head(ctx, dot, from)
	if err != nil {
		return left, err
	}

	left, err = git.stage(ctx, from, head)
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
// what stays out: first the committed ones, by their names in head, and then each
// other one that no ignore rule matches. Repositories that from doesn't have stay
// out. Git never starts in a repository inside, because no entry of the index is
// one until the files are in.
func (r repository) stage(ctx context.Context, from, head string) (Left, error) {
	var left Left

	// Git fails here for a from with a name that it refuses.
	err := r.run(ctx, "", nil, "read-tree", from)
	if err != nil {
		return left, err
	}

	start, err := r.start(ctx)
	if err != nil {
		return left, err
	}

	committed, submodules, err := r.committed(ctx, head)
	if err != nil {
		return left, err
	}

	committed = slices.DeleteFunc(committed, func(name string) bool {
		return !r.own(name, start.folders)
	})

	// Only a submodule of both commits can go back, with the entry of head.
	maps.DeleteFunc(submodules, func(name, _ string) bool { return start.submodules[name] == "" })

	// A file of from that's gone keeps its entry until the other files are in, so
	// that Git still takes its folder for one of the workspace. One with a file or
	// a folder at its name, but not committed anymore, goes first.
	gone, inTheWay := r.split(start, committed)

	err = r.remove(ctx, slices.Concat(inTheWay, slices.Collect(maps.Keys(start.submodules))))
	if err != nil {
		return left, err
	}

	err = r.add(ctx, committed)
	if err != nil {
		return left, err
	}

	left.Nested, err = r.addOthers(ctx, start.submodules)
	if err != nil {
		return left, err
	}

	err = r.remove(ctx, gone)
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

// split sorts the files of from that committed lacks: those with nothing at their
// names anymore, and those with a file or a folder there.
func (r repository) split(start index, committed []string) ([]string, []string) {
	kept := make(map[string]bool, len(committed))
	for _, name := range committed {
		kept[name] = true
	}

	var gone, inTheWay []string

	for _, name := range start.files {
		switch {
		case kept[name]:
		case r.own(name, start.folders) || realFolder(r.Workspace, name):
			inTheWay = append(inTheWay, name)
		default:
			gone = append(gone, name)
		}
	}

	return gone, inTheWay
}

// remove takes the entries with these names out of the index.
func (r repository) remove(ctx context.Context, entries []string) error {
	if len(entries) == 0 {
		return nil
	}

	return r.run(ctx, strings.Join(entries, "\x00")+"\x00", nil,
		"update-index", "-z", "--force-remove", "--stdin")
}

// index is what the index of from has.
type index struct {
	files      []string
	submodules map[string]string // The repositories by path, with their entries.
	folders    map[string]bool   // The folders that it has files in.
}

func (r repository) start(ctx context.Context) (index, error) {
	listed, err := r.output(ctx, "ls-files", "-z", "--stage")
	found := index{files: nil, submodules: map[string]string{}, folders: map[string]bool{}}

	for entry := range strings.SplitSeq(listed, "\x00") {
		_, name, whole := strings.Cut(entry, "\t")

		switch {
		case !whole:
		case strings.HasPrefix(entry, gitlink):
			found.submodules[name] = entry
		default:
			found.files = append(found.files, name)
		}

		for folder := path.Dir(name); folder != "."; folder = path.Dir(folder) {
			found.folders[folder] = true
		}
	}

	return found, err
}

// capped holds at most listBytes of output.
type capped struct{ held bytes.Buffer }

func (c *capped) Write(output []byte) (int, error) {
	if c.held.Len()+len(output) > listBytes {
		return 0, errTooLarge
	}

	written, _ := c.held.Write(output) // A Buffer returns no error.

	return written, nil
}

// committed returns the names of the files and links of a commit, and the entries
// of its repositories by path. They're the agent's word, and nothing of the files'
// contents gets into the patch.
func (r repository) committed(
	ctx context.Context, head string,
) ([]string, map[string]string, error) {
	var listed capped

	err := r.run(ctx, "", &listed, "ls-tree", "-r", "-z", head)

	switch {
	case err != nil && ctx.Err() != nil:
		return nil, nil, err
	case err != nil:
		return nil, nil, fmt.Errorf("%w: %w", ErrBadHead, err)
	}

	files, submodules := []string{}, map[string]string{}

	for entry := range strings.SplitSeq(listed.held.String(), "\x00") {
		_, name, found := strings.Cut(entry, "\t")

		switch {
		case !found:
		case strings.HasPrefix(entry, gitlink):
			submodules[name] = entry
		default:
			files = append(files, name)
		}
	}

	return files, submodules, nil
}

// own says whether name is a file or link of the workspace itself: no link leads
// to it, and it's in no repository inside. A folder that from has files in isn't
// one, also if it has a .git now.
func (r repository) own(name string, folders map[string]bool) bool {
	// A name that leaves the workspace, or that has another way to say it.
	if !filepath.IsLocal(name) || path.Clean(name) != name {
		return false
	}

	parts := strings.Split(name, "/")
	folder := ""

	for _, part := range parts[:len(parts)-1] {
		folder = path.Join(folder, part)

		info, err := os.Lstat(filepath.Join(r.Workspace, folder))
		if err != nil || !info.IsDir() {
			return false
		}

		// Only in a real folder, so that the lookup stays in the workspace.
		_, err = os.Lstat(filepath.Join(r.Workspace, folder, ".git"))
		if err == nil && !folders[folder] {
			return false
		}
	}

	return r.fileOrLink(name)
}

func (r repository) fileOrLink(name string) bool {
	info, err := os.Lstat(filepath.Join(r.Workspace, name))
	if err != nil {
		return false
	}

	return info.Mode().IsRegular() || info.Mode()&fs.ModeSymlink != 0
}

// add puts these files of the workspace into the index, also in place of an entry
// of a file or folder that's in the way. Unlike git add, it takes no notice of
// ignore rules, and it skips a name that Git refuses.
func (r repository) add(ctx context.Context, files []string) error {
	if len(files) == 0 {
		return nil
	}

	return r.run(ctx, strings.Join(files, "\x00")+"\x00", nil,
		"update-index", "--add", "--replace", "-z", "--stdin")
}

// addOthers adds each file that isn't in the index and that no ignore rule
// matches, and the repository in place of each submodule. It returns the sorted
// folders of the other repositories.
func (r repository) addOthers(
	ctx context.Context, submodules map[string]string,
) ([]string, error) {
	others, err := r.output(ctx, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}

	var files, nested []string

	for name := range strings.SplitSeq(others, "\x00") {
		folder, isFolder := strings.CutSuffix(name, "/")

		switch {
		case name == "":
		case !isFolder:
			files = append(files, name)
		case submodules[folder] != "":
			files = append(files, folder)
		default:
			nested = append(nested, folder)
		}
	}

	slices.Sort(nested)

	return nested, r.add(ctx, files)
}

// names counts the names in the output of a command with -z.
type names int

func (n *names) Write(output []byte) (int, error) {
	*n += names(bytes.Count(output, []byte{0}))

	return len(output), nil
}

// restore puts back each submodule whose folder has nothing in the index, such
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
