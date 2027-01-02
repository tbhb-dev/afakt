// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package patch_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/guest/patch"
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
