// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package patch_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/patch"
)

// ignoring is a workspace whose start commit ignores each *.log file.
func ignoring(tb testing.TB) workspace {
	tb.Helper()

	return newWorkspace(tb, func(w workspace) { w.write(ignoreFile, "*.log\n") })
}

// force commits a file that an ignore rule matches.
func (w workspace) force(name, content string) {
	w.t.Helper()

	w.write(name, content)
	w.git("add", "-f", "--", name)
	w.git("commit", "-q", "-m", "forced")
}

func (w workspace) remove(name string) {
	w.t.Helper()

	must(w.t, os.RemoveAll(filepath.Join(w.source.Workspace, name)))
}

// moveOut takes name out of the workspace, and returns where it is now.
func (w workspace) moveOut(name string) string {
	w.t.Helper()

	to := filepath.Join(w.t.TempDir(), "moved")
	must(w.t, os.Rename(filepath.Join(w.source.Workspace, name), to))

	return to
}

// has checks which names the tree of the applied patch has and lacks.
func (w workspace) has(diff string, present, absent []string) {
	w.t.Helper()

	tree := w.applied(diff)

	for _, name := range present {
		if !strings.Contains(tree, "\t"+name+"\n") {
			w.t.Errorf("no %q in:\n%s", name, tree)
		}
	}

	for _, name := range absent {
		if strings.Contains(tree, "\t"+name+"\n") {
			w.t.Errorf("%q in:\n%s", name, tree)
		}
	}
}

// Property: the patch deletes a file that the agent took out of its commits, also
// when an ignore rule matches the copy that stays on the disk.
func TestCommittedRemoval(t *testing.T) {
	t.Parallel()

	repo := newWorkspace(t)
	repo.git("rm", "-q", "--cached", "a")
	repo.write(ignoreFile, "a\n")
	repo.commit()

	diff, left := repo.patchAndLeft()
	repo.has(diff, []string{inFolder, ignoreFile}, []string{"a"})

	if left.Ignored != 1 {
		t.Errorf("%d files ignored", left.Ignored)
	}
}

// Property: a file that the agent added by force and committed is in the patch,
// as it is on the disk, wherever the ref of HEAD is.
func TestForcedCommit(t *testing.T) {
	t.Parallel()

	for name, prepare := range map[string]func(workspace){
		"loose ref": func(workspace) {},
		"packed ref": func(repo workspace) {
			repo.git("tag", "-a", "-m", "tag", "v1") // A tag has a peeled line.
			repo.git("pack-refs", "--all", "--prune")
			branch := strings.TrimSpace(repo.git("symbolic-ref", "HEAD"))

			_, err := os.Lstat(filepath.Join(repo.source.Workspace, ".git", branch))
			if !errors.Is(err, fs.ErrNotExist) {
				repo.t.Fatalf("the ref isn't packed: %v", err)
			}
		},
		"detached HEAD": func(w workspace) { w.git("checkout", "-q", "--detach") },
		"ref that names a ref": func(w workspace) {
			w.git("symbolic-ref", "refs/heads/other", strings.TrimSpace(w.git("symbolic-ref", "HEAD")))
			w.git("symbolic-ref", "HEAD", "refs/heads/other")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repo := ignoring(t)
			repo.force("x.log", "forced\n")
			prepare(repo)

			diff, left := repo.patchAndLeft()
			repo.has(diff, []string{"x.log"}, nil)

			if !strings.Contains(diff, "+forced\n") || left.Ignored != 0 {
				t.Errorf("%d files ignored, patch:\n%s", left.Ignored, diff)
			}

			repo.write("x.log", "changed\n") // Without a commit.

			if diff = repo.patch(); !strings.Contains(diff, "+changed\n") {
				t.Errorf("patch:\n%s", diff)
			}

			repo.remove("x.log")

			if diff = repo.patch(); diff != "" {
				t.Errorf("patch of a committed file that was deleted:\n%s", diff)
			}
		})
	}
}

// Property: uncommitted changes are in the patch, but for new files that an
// ignore rule matches, staged or not, which are counted.
func TestUncommitted(t *testing.T) {
	t.Parallel()

	repo := ignoring(t)
	repo.write("a", "edited\n")
	repo.remove(inFolder)
	repo.write(newName, "new\n")
	repo.write("staged.log", "")
	repo.git("add", "-f", "staged.log")
	repo.write("untracked.log", "")

	diff, left := repo.patchAndLeft()
	repo.has(diff, []string{"a", newName}, []string{inFolder, "staged.log", "untracked.log"})

	if left.Ignored != 2 || !strings.Contains(diff, "+edited\n") {
		t.Errorf("%d files ignored, patch:\n%s", left.Ignored, diff)
	}
}

// Property: a folder with a .git that the start commit has files in is no
// repository inside, and any other is one, also with committed files.
func TestCommittedInRepositories(t *testing.T) {
	t.Parallel()

	repo := ignoring(t)
	repo.force("dir/c.log", "c")
	repo.force("new/d.log", "d")
	repo.force("ignored.log/e", "e")

	for _, folder := range []string{"dir", newName, "ignored.log"} {
		repo.git("init", "-q", folder)
	}

	diff, left := repo.patchAndLeft()
	repo.has(diff, []string{inFolder, "dir/c.log"}, []string{"new/d.log", "ignored.log/e"})

	if !slices.Equal(left.Nested, []string{newName}) {
		t.Errorf("nested repositories: %q", left.Nested)
	}
}

// Property: a folder of the start commit is no repository inside, also with a
// .git and none of its old files.
func TestStartFolderMadeAnew(t *testing.T) {
	t.Parallel()

	repo := newWorkspace(t)
	repo.remove("dir")
	repo.write("dir/new", "new\n")
	repo.git("init", "-q", "dir")

	diff, left := repo.patchAndLeft()
	repo.has(diff, []string{"a", "dir/new"}, []string{inFolder})

	if len(left.Nested) != 0 {
		t.Errorf("nested repositories: %q", left.Nested)
	}
}

// Property: no committed name gets the content of a file behind a link into the
// patch.
func TestCommittedBehindALink(t *testing.T) {
	t.Parallel()

	repo := ignoring(t)
	repo.force("d/e/x.log", "x\n")
	repo.force("f/y.log", "y\n")
	repo.force("g/z.log", "z\n")
	repo.link("g", "g") // A link to itself.

	outside := repo
	outside.source.Workspace = t.TempDir()
	outside.write("e/x.log", "secret\n")
	outside.write("y.log", "secret\n")

	repo.link("d", outside.source.Workspace)
	repo.link("f/y.log", filepath.Join(outside.source.Workspace, "y.log"))

	diff := repo.patch()
	repo.has(diff, []string{"d", "f/y.log", "g"}, []string{"d/e/x.log", "g/z.log"})

	if strings.Contains(diff, "secret\n") {
		t.Errorf("patch:\n%s", diff)
	}
}

// Property: after HEAD moved to an unrelated commit, the patch still has the
// files of the workspace, and what that commit has.
func TestUnrelatedHead(t *testing.T) {
	t.Parallel()

	repo := ignoring(t)
	repo.git("checkout", "-q", "--orphan", "other")
	repo.git("rm", "-qr", "--cached", ".")
	repo.force("c.log", "c\n")

	repo.has(repo.patch(), []string{"a", inFolder, ignoreFile, "c.log"}, nil)

	// A branch without a commit has the files of the start commit as committed.
	repo.git("checkout", "-q", "--orphan", "unborn")

	diff, left := repo.patchAndLeft()
	repo.has(diff, []string{"a", inFolder, ignoreFile}, []string{"c.log"})

	if left.Ignored != 1 {
		t.Errorf("%d files ignored", left.Ignored)
	}
}

// Property: a name that Git refuses, or that's no file anymore, doesn't end the
// patch, committed or not.
func TestNamesLeftOut(t *testing.T) {
	t.Parallel()

	repo := ignoring(t)
	repo.force("y.log", "y\n")
	repo.write("git~1", "committed\n")
	repo.git("-c", "core.protectNTFS=false", "add", "git~1")
	repo.git("-c", "core.protectNTFS=false", "commit", "-qm", "refused")
	repo.write(".GIT/f", "f\n")
	repo.write(`x\.git`, "x\n")
	repo.link(".gitmodules", "a")
	repo.write(newName, "new\n")

	pipe := filepath.Join(repo.source.Workspace, "a")
	socket := filepath.Join(repo.source.Workspace, inFolder)
	repo.remove("a")
	repo.remove(inFolder)
	repo.remove("y.log")
	must(t, unix.Mkfifo(pipe, 0o600))
	must(t, unix.Mknod(socket, unix.S_IFSOCK|0o600, 0))
	repo.write("y.log/z", "z\n")

	var out bytes.Buffer

	_, err := repo.source.Write(context.Background(), repo.from, &out)
	must(t, err)

	// The clone can't have the pipe and the socket of the workspace.
	repo.has(out.String(), []string{newName},
		[]string{"a", inFolder, "y.log", "git~1", ".GIT/f", `"x\\.git"`, ".gitmodules"})
}

// object writes an object as the agent could, also one that Git wouldn't make.
func (w workspace) object(kind, content string) string {
	w.t.Helper()

	command := exec.CommandContext(w.t.Context(), "git", "hash-object", "-w", "--literally",
		"--stdin", "-t")
	command.Args = append(command.Args, kind)
	command.Dir = w.source.Workspace
	command.Stdin = strings.NewReader(content)
	out, err := command.Output()
	must(w.t, err)

	return strings.TrimSpace(string(out))
}

// entry is one of a tree object.
func (w workspace) entry(mode, name, object string) string {
	w.t.Helper()

	raw, err := hex.DecodeString(object)
	must(w.t, err)

	return mode + " " + name + "\x00" + string(raw)
}

// detach makes HEAD a new commit of the tree.
func (w workspace) detach(tree string) {
	w.t.Helper()

	commit := strings.TrimSpace(w.git("commit-tree", "-m", "made", tree))
	w.write(".git/HEAD", commit+"\n")
}

// Property: a name in the tree of HEAD is only a name in the workspace. One that
// leaves it, or that's a repository where the start commit has a file, gets
// nothing into the patch.
func TestHostileTree(t *testing.T) {
	t.Parallel()

	repo := newWorkspace(t)
	secret := filepath.Join(t.TempDir(), "secret")
	must(t, os.WriteFile(secret, []byte("secret\n"), 0o600))

	outside, err := filepath.Rel(repo.source.Workspace, secret)
	must(t, err)

	blob := repo.object("blob", "made up\n")

	var tree strings.Builder
	for _, name := range []string{
		outside, secret, "dir/../" + outside, ".git/config", ".git/HEAD", "dir//b", "dir/./b",
		strings.Repeat("n", 5000), "missing",
	} {
		tree.WriteString(repo.entry("100644", name, blob))
	}

	tree.WriteString(repo.entry("100644", "a", strings.Repeat("0", 40)))
	tree.WriteString(repo.entry("160000", "gone", repo.from))
	repo.detach(repo.object("tree", tree.String()))

	if diff := repo.patch(); diff != "" {
		t.Errorf("patch:\n%s", diff)
	}
}

// refusesHead checks that there's no patch, because of HEAD.
func (w workspace) refusesHead() {
	w.t.Helper()

	var out bytes.Buffer

	_, err := w.source.Write(context.Background(), w.from, &out)
	if !errors.Is(err, patch.ErrBadHead) || errors.Is(err, patch.ErrBadFrom) || out.Len() != 0 {
		w.t.Errorf("got %v and %d bytes", err, out.Len())
	}

	w.clean()
}

// Property: without a HEAD whose commit can be read, there's no patch.
func TestBadHead(t *testing.T) {
	t.Parallel()

	all := badFiles()
	maps.Copy(all, badRefs())
	maps.Copy(all, badCommits())

	for name, spoilt := range all {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repo := ignoring(t)
			repo.git("checkout", "-q", "-b", "main-of-agent")
			repo.force("x.log", "forced\n")
			repo.write("a", "changed\n")
			spoilt(repo)
			repo.refusesHead()
		})
	}
}

const branch = ".git/refs/heads/main-of-agent"

// A spoil leaves no HEAD whose commit can be read.
type spoil = func(workspace)

func set(name, content string) spoil {
	return func(repo workspace) { repo.write(name, content) }
}

func linked(name string) spoil {
	return func(repo workspace) { repo.link(name, repo.moveOut(name)) }
}

func packed(then spoil) spoil {
	return func(repo workspace) {
		repo.git("pack-refs", "--all", "--prune")
		then(repo)
	}
}

// badFiles has a link, or another thing that isn't there to read.
func badFiles() map[string]spoil {
	return map[string]spoil{
		"no HEAD":                  func(repo workspace) { repo.remove(".git/HEAD") },
		"link as HEAD":             linked(".git/HEAD"),
		"link as the ref":          linked(branch),
		"link as a folder of refs": linked(".git/refs/heads"),
		"link as refs":             linked(".git/refs"),
		"no refs":                  func(repo workspace) { repo.remove(".git/refs") },
		"link as packed-refs":      packed(linked(".git/packed-refs")),
		".git is a file": func(repo workspace) {
			repo.write(".git", "gitdir: "+repo.moveOut(".git")+"\n")
		},
		"link as .git": linked(".git"),
		"pipe as HEAD": func(repo workspace) {
			repo.remove(".git/HEAD")
			must(repo.t, unix.Mkfifo(filepath.Join(repo.source.Workspace, ".git/HEAD"), 0o600))
		},
		"folder as the ref": func(repo workspace) {
			repo.remove(branch)
			must(repo.t, os.Mkdir(filepath.Join(repo.source.Workspace, branch), 0o700))
		},
		"folder of reftable": set(".git/reftable/tables.list", ""),
		"commondir":          set(".git/commondir", ".\n"),
	}
}

// badRefs has a HEAD or a ref that says no commit.
func badRefs() map[string]spoil {
	return map[string]spoil{
		"empty HEAD":       set(".git/HEAD", ""),
		"large HEAD":       set(".git/HEAD", "ref: refs/heads/x"+strings.Repeat("\n", 5000)),
		"HEAD of no form":  set(".git/HEAD", "main\n"),
		"name out of refs": set(".git/HEAD", "ref: HEAD\n"),
		"name that leads up": func(repo workspace) {
			repo.write("id", repo.from+"\n")
			repo.write(".git/HEAD", "ref: refs/../../id\n")
		},
		"empty ref":              set(branch, ""),
		"short ID":               set(branch, "0123abc\n"),
		"ref that names itself":  set(branch, "ref: refs/heads/main-of-agent\n"),
		"broken packed-refs":     packed(set(".git/packed-refs", "garbage\n")),
		"large packed-refs":      packed(set(".git/packed-refs", strings.Repeat("#\n", 9<<20))),
		"name that reftable has": set(".git/HEAD", "ref: refs/heads/.invalid\n"),
		"packed-refs cut short": packed(func(repo workspace) {
			repo.write(".git/packed-refs", repo.from)
		}),
	}
}

// badCommits has an ID of no commit that the objects have.
func badCommits() map[string]spoil {
	return map[string]spoil{
		"commit that isn't there": set(branch, strings.Repeat("1", 40)+"\n"),
		"ID of the other format":  set(branch, strings.Repeat("1", 64)+"\n"),
		"tree in place of a commit": func(repo workspace) {
			repo.write(branch, repo.git("rev-parse", "HEAD^{tree}"))
		},
		"tree that isn't there": func(repo workspace) {
			tree := strings.TrimSpace(repo.git("rev-parse", "HEAD^{tree}"))
			repo.remove(".git/objects/" + tree[:2] + "/" + tree[2:])
		},
		// A few small objects that name one tree over and over.
		"tree too large to list": func(repo workspace) {
			object, mode, kind := repo.object("blob", ""), "100644", "tree"

			for range 3 {
				var tree strings.Builder

				for i := range 64 {
					name := fmt.Sprintf("%02d%s", i, strings.Repeat("n", 250))
					tree.WriteString(repo.entry(mode, name, object))
				}

				object, mode = repo.object(kind, tree.String()), "40000"
			}

			repo.detach(object)
		},
	}
}

// Property: a repository with reftable has no patch, and no branch without a
// commit, also with only one of the two signs.
func TestReftable(t *testing.T) {
	t.Parallel()

	for name, spoilt := range map[string]spoil{
		"as Git made it":     func(workspace) {},
		"without the folder": func(repo workspace) { repo.remove(".git/reftable") },
		"without the name":   set(".git/HEAD", "ref: refs/heads/main\n"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repo := newWorkspace(t, func(w workspace) {
				w.remove(".git")
				w.git("init", "-q", "--ref-format=reftable")
			})
			spoilt(repo)
			repo.refusesHead()
		})
	}
}
