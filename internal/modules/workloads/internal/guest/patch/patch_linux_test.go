// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package patch_test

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
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/patch"
)

// Names that many tests use.
const (
	ignoreFile = ".gitignore"
	inFolder   = "dir/b"
	nestedName = "inner"
	newName    = "new"
	entryA     = "\ta\n" // of a tree
)

// workspace is an agent's repository, and where its patches are made.
type workspace struct {
	t      testing.TB
	source patch.Source
	from   string // The start commit.
}

// newWorkspace has one commit with the files "a" and inFolder, after prepare.
func newWorkspace(tb testing.TB, prepare ...func(workspace)) workspace {
	tb.Helper()

	source := patch.Source{Workspace: tb.TempDir(), Scratch: tb.TempDir()}
	repo := workspace{tb, source, ""}
	repo.git("init", "-q")
	repo.write("a", "one\n")
	repo.write(inFolder, "two\r\n")

	for _, step := range prepare {
		step(repo)
	}

	repo.commit()
	repo.from = strings.TrimSpace(repo.git("rev-parse", "HEAD"))

	return repo
}

func must(tb testing.TB, err error) {
	tb.Helper()

	if err != nil {
		tb.Fatal(err)
	}
}

// run runs the agent's own Git, with whatever settings the agent has.
func run(tb testing.TB, folder string, args ...string) (string, error) {
	tb.Helper()

	// A commit would start maintenance in the background, which changes .git later.
	command := exec.CommandContext(tb.Context(), "git", "-c", "maintenance.auto=false")
	command.Args = append(command.Args, args...)
	command.Dir = folder
	command.Env = append(command.Environ(),
		"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.invalid",
		"GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.invalid")
	out, err := command.Output()

	return string(out), err
}

func (w workspace) git(args ...string) string {
	w.t.Helper()

	out, err := run(w.t, w.source.Workspace, args...)
	if err != nil {
		w.t.Fatalf("git %q: %v", args, err)
	}

	return out
}

// write makes a file, also where a file or a folder is in the way.
func (w workspace) write(name, content string) {
	w.t.Helper()

	path := w.source.Workspace
	for part := range strings.SplitSeq(name, "/") {
		info, err := os.Lstat(path)
		if err == nil && !info.IsDir() {
			must(w.t, os.Remove(path))
		}

		must(w.t, os.MkdirAll(path, 0o700))
		path = filepath.Join(path, part)
	}

	must(w.t, os.RemoveAll(path))
	must(w.t, os.WriteFile(path, []byte(content), 0o600))
}

func (w workspace) commit() {
	w.git("add", "-A")
	w.git("commit", "-q", "--allow-empty", "-m", "checkpoint")
}

// state is each file of the workspace with its .git, but for the times of
// objects, which every Git that borrows them sets.
func (w workspace) state() string {
	w.t.Helper()

	var state strings.Builder

	root, err := os.OpenRoot(w.source.Workspace)
	must(w.t, err)

	defer func() { _ = root.Close() }()

	must(w.t, fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		must(w.t, err)

		info, err := entry.Info()
		must(w.t, err)

		content, _ := root.Readlink(path)
		if info.Mode().IsRegular() {
			data, err := root.ReadFile(path)
			must(w.t, err)

			content = string(data)
		}

		changed := info.ModTime()
		if strings.HasPrefix(path, ".git/objects") {
			changed = time.Time{}
		}

		fmt.Fprintf(&state, "%q %v %v %q\n", path, info.Mode(), changed, content)

		return nil
	}))

	return state.String()
}

// patch makes a patch, and checks that the call changed nothing and left nothing.
func (w workspace) patch() string {
	w.t.Helper()

	diff, _ := w.patchAndLeft()

	return diff
}

// patchAndLeft is patch, with what the patch leaves out.
func (w workspace) patchAndLeft() (string, patch.Left) {
	w.t.Helper()

	before := w.state()

	var out bytes.Buffer

	left, err := w.source.Write(context.Background(), w.from, &out)
	must(w.t, err)

	if after := w.state(); after != before {
		w.t.Errorf("the workspace changed:\n%s\nbefore:\n%s", after, before)
	}

	w.clean()

	return out.String(), left
}

func (w workspace) clean() {
	w.t.Helper()

	left, err := os.ReadDir(w.source.Scratch)
	if err != nil || len(left) != 0 {
		w.t.Errorf("scratch has %v: %v", left, err)
	}
}

// applied is the tree of a new clone at the start commit with the patch.
func (w workspace) applied(diff string) string {
	w.t.Helper()

	clone := w
	clone.source.Workspace = w.t.TempDir()
	clone.git("clone", "-q", "--no-checkout", w.source.Workspace, ".")
	clone.git("checkout", "-q", w.from)

	file := filepath.Join(w.t.TempDir(), "patch")
	must(w.t, os.WriteFile(file, []byte(diff), 0o600))
	clone.git("apply", "--index", "--allow-empty", "--whitespace=nowarn", file)

	return clone.git("ls-tree", "-r", strings.TrimSpace(clone.git("write-tree")))
}

// step does what needs no other choice.
func (w workspace) step(step, file string) {
	w.t.Helper()

	literal := ":(literal)" + file

	switch step {
	case "delete":
		// Also where a link or a file is in the way.
		_ = os.RemoveAll(filepath.Join(w.source.Workspace, file))
	case "stage":
		w.git("add", "-A")
	case "commit":
		w.commit()
	case "force": // Fails for a file that isn't there.
		_, _ = run(w.t, w.source.Workspace, "add", "-f", "--", literal)
		w.git("commit", "-q", "--allow-empty", "-m", "forced")
	case "forget": // The same.
		_, _ = run(w.t, w.source.Workspace, "rm", "-qrf", "--cached", "--", literal)
		w.git("commit", "-q", "--allow-empty", "-m", "forgotten")
	}
}

// link puts a link to target in the place of name, and the folders on the way.
func (w workspace) link(name, target string) {
	w.t.Helper()

	path := filepath.Join(w.source.Workspace, name)

	w.write(name, "")
	must(w.t, os.Remove(path))
	must(w.t, os.Symlink(target, path))
}

// Property: the patch, applied to a clone at the start commit, has the tree of
// the committed files in the workspace and of each other file that no ignore
// rule matches, and the call changes nothing there.
func TestRoundTrip(t *testing.T) {
	t.Parallel()

	name := rapid.SampledFrom([]string{
		"a", "dir", inFolder, newName, "a b", `q"uote`, "new\nline", "tab\t", `back\slash`,
		"latin\xff", "-dash", ":(glob)*", "dir/c/é",
	})
	content := rapid.SampledFrom([]string{"", "x\n", "x\r\ny\r\n", "\x00\x01\xfe", "no newline"})

	steps := []string{
		"edit",
		"delete",
		"mode",
		"link",
		"stage",
		"commit",
		"ignore",
		"force",
		"forget",
	}
	rules := []string{"a\n", "new\n", "dir\n", "dir/b\n", "*\n"}

	rapid.Check(t, func(check *rapid.T) {
		repo := newWorkspace(t)

		for range rapid.IntRange(0, 8).Draw(check, "steps") {
			file := name.Draw(check, "name")

			switch step := rapid.SampledFrom(steps).Draw(check, "step"); step {
			case "edit":
				repo.write(file, content.Draw(check, "content"))
			case "mode":
				mode := rapid.SampledFrom([]os.FileMode{0o600, 0o700}).Draw(check, "mode")
				chmod(t, filepath.Join(repo.source.Workspace, file), mode)
			case "link":
				repo.link(file, name.Draw(check, "target"))
			case "ignore":
				repo.write(ignoreFile, rapid.SampledFrom(rules).Draw(check, "rule"))
			default:
				repo.step(step, file)
			}
		}

		diff := repo.patch()
		// The index of HEAD, with each file as it is now, and what no rule matches.
		repo.git("reset", "-q")
		repo.git("add", "-A")
		// Git keeps a file when a link to itself took the place of its folder.
		for file := range strings.SplitSeq(repo.git("ls-files", "-z"), "\x00") {
			_, err := os.Lstat(filepath.Join(repo.source.Workspace, file))
			if err != nil {
				repo.git("update-index", "--force-remove", "--", file)
			}
		}

		want := repo.git("ls-tree", "-r", strings.TrimSpace(repo.git("write-tree")))

		got := repo.applied(diff)
		if got != want {
			check.Fatalf("applied:\n%s\nwant:\n%s\npatch:\n%s", got, want, diff)
		}
	})
}

// chmod sets the mode of a regular file, if path is one.
func chmod(tb testing.TB, path string, mode os.FileMode) {
	tb.Helper()

	info, err := os.Lstat(path)
	if err == nil && info.Mode().IsRegular() {
		must(tb, os.Chmod(path, mode))
	}
}

// planted is a program that leaves a mark when something runs it.
func planted(tb testing.TB) (string, func() bool) {
	tb.Helper()

	folder := tb.TempDir()
	program, mark := filepath.Join(folder, "program"), filepath.Join(folder, "mark")
	script := "#!/bin/sh\ntouch " + mark + "\nexec cat \"$@\" 2>/dev/null\n"
	must(tb, os.WriteFile(program, []byte(script), 0o600))
	chmod(tb, program, 0o700) // A hook has to be executable.

	return program, func() bool {
		_, err := os.Stat(mark)

		return err == nil
	}
}

// A plant makes the agent's Git run program, and returns the variables of the
// environment that it takes.
type plant func(w workspace, program string) map[string]string

// plants has a way for each place where Git reads which program to run.
func plants() map[string]plant {
	config := func(key string, attributes ...string) plant {
		return func(w workspace, program string) map[string]string {
			w.git("config", key, program)
			w.write(".gitattributes", strings.Join(attributes, "\n"))

			return nil
		}
	}
	file := func(w workspace, content string) string {
		path := filepath.Join(w.t.TempDir(), "config")
		must(w.t, os.WriteFile(path, []byte(content), 0o600))

		return path
	}

	return map[string]plant{
		"hook": func(w workspace, program string) map[string]string {
			must(w.t, os.Symlink(program,
				filepath.Join(w.source.Workspace, ".git/hooks/post-index-change")))

			return nil
		},
		"fsmonitor":      config("core.fsmonitor"),
		"clean filter":   config("filter.x.clean", "* filter=x"),
		"process filter": config("filter.x.process", "* filter=x"),
		"textconv":       config("diff.x.textconv", "* diff=x"),
		"diff driver":    config("diff.x.command", "* diff=x"),
		"external diff":  config("diff.external"),
		"included settings": func(w workspace, program string) map[string]string {
			w.git("config", "include.path", file(w, "[core]\nfsmonitor="+program))

			return nil
		},
		"home folder": func(w workspace, program string) map[string]string {
			settings := file(w, "[filter \"x\"]\nclean="+program)
			must(w.t, os.Rename(settings, filepath.Join(filepath.Dir(settings), ".gitconfig")))
			w.write(".gitattributes", "* filter=x")

			return map[string]string{"HOME": filepath.Dir(settings)}
		},
		"global settings": func(w workspace, program string) map[string]string {
			w.write(".gitattributes", "* filter=x")

			return map[string]string{
				"GIT_CONFIG_GLOBAL": file(w, "[filter \"x\"]\nclean="+program),
			}
		},
		"setting in the environment": func(w workspace, program string) map[string]string {
			w.write(".gitattributes", "* filter=x")

			return map[string]string{
				"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "filter.x.clean",
				"GIT_CONFIG_VALUE_0": program,
			}
		},
		"diff in the environment": func(_ workspace, program string) map[string]string {
			return map[string]string{"GIT_EXTERNAL_DIFF": program}
		},
	}
}

// Property: nothing of the agent's Git folder, home folder, attributes, or
// environment runs a program. The agent's own Git shows that each one would.
func TestNothingRuns(t *testing.T) {
	for name, plant := range plants() {
		t.Run(name, func(t *testing.T) {
			repo := newWorkspace(t)
			program, ran := planted(t)

			for key, value := range plant(repo, program) {
				t.Setenv(key, value)
			}

			repo.write("a", "changed\n")
			repo.patch()

			if ran() {
				t.Fatal("the planted program ran")
			}

			for _, args := range [][]string{{"status"}, {"add", "-A"}, {"diff", "--cached"}} {
				_, _ = run(t, repo.source.Workspace, args...)
			}

			if !ran() {
				t.Error("the agent's Git doesn't run it either, so this shows nothing")
			}
		})
	}
}

// repositoryIn makes a repository in the folder name, with settings that run
// program at a git status.
func (w workspace) repositoryIn(name, program string) {
	w.t.Helper()

	inner := w
	inner.source.Workspace = filepath.Join(w.source.Workspace, name)
	must(w.t, os.MkdirAll(inner.source.Workspace, 0o700))
	inner.git("init", "-q")
	inner.write("a", "a\n")
	inner.commit()
	inner.plant(program)
}

// plant gives the repository settings that run program, and a changed file.
func (w workspace) plant(program string) {
	w.git("config", "core.fsmonitor", program)
	w.git("config", "filter.x.clean", program)
	w.write(".gitattributes", "* filter=x")
	w.write("a", "changed\n")
}

// change is something that the agent does with the repositories inside, and
// what the tree of the patch then has and lacks.
type change struct {
	do           func(workspace, string)
	kept, absent string
	nested       []string // what the answer names
}

func changes(module workspace, submodule string) map[string]change {
	const made = "made" // a folder with a repository that has no commit

	remove := func(w workspace, name string) {
		must(w.t, os.RemoveAll(filepath.Join(w.source.Workspace, name)))
	}

	return map[string]change{
		"empty submodule": {func(workspace, string) {}, submodule, "", nil},
		"repository in the submodule": {func(w workspace, p string) {
			w.git("clone", "-q", module.source.Workspace, "sub")

			inner := w
			inner.source.Workspace = filepath.Join(w.source.Workspace, "sub")
			inner.plant(p)
		}, submodule, "sub/", nil},
		"removed submodule": {
			func(w workspace, _ string) { remove(w, "sub") },
			entryA,
			"sub\n",
			nil,
		},
		"files in the submodule": {func(w workspace, _ string) {
			w.write("sub/g", "g")
		}, "\tsub/g\n", submodule, nil},
		"new repository": {func(w workspace, p string) {
			w.repositoryIn("new/inner", p)
		}, submodule, nestedName, []string{"new/inner"}},
		"repository without a commit": {func(w workspace, _ string) {
			must(w.t, os.Mkdir(filepath.Join(w.source.Workspace, made), 0o700))
			w.git("init", "-q", made)
			w.write(made+"/f", "f")
		}, submodule, made, []string{made}},
		"repository in place of a file": {func(w workspace, p string) {
			remove(w, "a")
			w.repositoryIn("a", p)
		}, submodule, entryA, []string{"a"}},
	}
}

// committedChanges is what the agent commits about the repositories inside.
func committedChanges(submodule string) map[string]change {
	// A revision that no folder has, for a submodule whose folder stays empty.
	revision := strings.Repeat("1", 40)
	link := func(w workspace, name string) {
		w.git("update-index", "--add", "--cacheinfo", "160000,"+revision+","+name)
		w.git("commit", "-q", "-m", "revision")
	}

	return map[string]change{
		"committed revision of the submodule": {func(w workspace, _ string) {
			link(w, "sub")
		}, "160000 commit " + revision + "\tsub\n", submodule, nil},
		"committed submodule that the start commit lacks": {func(w workspace, _ string) {
			must(w.t, os.Mkdir(filepath.Join(w.source.Workspace, newName), 0o700))
			link(w, newName)
		}, submodule, "\t" + newName + "\n", nil},
		"committed files in place of the submodule": {func(w workspace, _ string) {
			w.write(ignoreFile, "*.log\n")
			w.write("sub/g.log", "g")
			w.git("rm", "-q", "--cached", "sub")
			w.git("add", "-f", "sub/g.log")
			w.commit()
		}, "\tsub/g.log\n", submodule, nil},
		"committed files of a repository in the submodule": {func(w workspace, p string) {
			w.git("rm", "-q", "--cached", "sub")
			w.write("sub/g", "g")
			w.git("add", "sub/g")
			w.git("commit", "-q", "-m", "files")
			w.repositoryIn("sub", p)
		}, "\tsub\n", "sub/g", nil},
		"committed removal of the submodule": {func(w workspace, _ string) {
			must(w.t, os.RemoveAll(filepath.Join(w.source.Workspace, "sub")))
			w.commit()
		}, entryA, "sub\n", nil},
		"committed removal that leaves the folder": {func(w workspace, _ string) {
			w.git("rm", "-q", "--cached", "sub")
			w.git("commit", "-q", "-m", "without")
		}, entryA, "\tsub\n", nil},
		"committed repository": {func(w workspace, p string) {
			w.repositoryIn(nestedName, p)
			w.git("-c", "core.fsmonitor=false", "add", nestedName)
			w.git("commit", "-q", "-m", "gitlink")
		}, submodule, nestedName, []string{nestedName}},
		"committed files of a repository": {func(w workspace, _ string) {
			w.write("new/f", "f")
			w.commit()
			w.git("init", "-q", newName)
		}, submodule, "new/f", []string{newName}},
	}
}

// Property: no settings of a repository inside run, only the start commit's
// submodules are repositories in the patch, and an empty one is as HEAD has it.
func TestRepositoriesInside(t *testing.T) {
	t.Parallel()

	// git status starts in a submodule that has the entry's commit checked out.
	module := newWorkspace(t)
	submodule := "160000 commit " + module.from + "\tsub\n"

	withSubmodule := func(w workspace) {
		w.write(".gitmodules", "[submodule \"sub\"]\n\tpath=sub\n\turl=./sub\n\tignore=none\n")
		must(w.t, os.Mkdir(filepath.Join(w.source.Workspace, "sub"), 0o700))
		w.git("add", "-A")
		w.git("update-index", "--add", "--cacheinfo", "160000,"+module.from+",sub")
	}

	all := changes(module, submodule)
	maps.Copy(all, committedChanges(submodule))

	for name, test := range all {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repo := newWorkspace(t, withSubmodule)
			program, ran := planted(t)
			test.do(repo, program)

			diff, left := repo.patchAndLeft()
			tree := repo.applied(diff)

			if ran() {
				t.Error("the planted program ran")
			}

			if !strings.Contains(tree, test.kept) ||
				test.absent != "" && strings.Contains(tree, test.absent) {
				t.Errorf("tree:\n%s", tree)
			}

			if !slices.Equal(left.Nested, test.nested) {
				t.Errorf("nested repositories: %q, want %q", left.Nested, test.nested)
			}
		})
	}
}

// head is the ID of the start commit, also before repo.from is set.
func head(repo workspace) string { return strings.TrimSpace(repo.git("rev-parse", "HEAD")) }

// folderOf is the folder with the loose object of the start commit.
func folderOf(repo workspace) string { return head(repo)[:2] }

// Property: Git follows no link of the agent's to objects, and reads none of the
// alternates that the agent's object store names.
func TestObjectsElsewhere(t *testing.T) {
	t.Parallel()

	move := func(w workspace, name string) string {
		to := filepath.Join(w.t.TempDir(), "moved")
		must(w.t, os.Rename(filepath.Join(w.source.Workspace, name), to))

		return to
	}
	link := func(w workspace, name, to string) {
		must(w.t, os.Symlink(to, filepath.Join(w.source.Workspace, name)))
	}
	alternates := func(w workspace) string {
		to := move(w, ".git/objects")
		must(w.t, os.MkdirAll(filepath.Join(w.source.Workspace, ".git/objects/info"), 0o700))

		return to + "\n"
	}

	for name, plant := range map[string]func(workspace){
		"link as objects": func(w workspace) { link(w, ".git/objects", move(w, ".git/objects")) },
		"alternates": func(w workspace) {
			w.write(".git/objects/info/alternates", alternates(w))
		},
		"link as alternates": func(w workspace) {
			list := filepath.Join(w.t.TempDir(), "list")
			must(w.t, os.WriteFile(list, []byte(alternates(w)), 0o600))
			link(w, ".git/objects/info/alternates", list)
		},
		"link as a folder of objects": func(w workspace) {
			link(w, ".git/objects/"+folderOf(w), move(w, ".git/objects/"+folderOf(w)))
		},
		"link as an object": func(w workspace) {
			object := ".git/objects/" + folderOf(w) + "/" + head(w)[2:]
			link(w, object, move(w, object))
		},
		"link as a pack": func(repo workspace) {
			repo.git("gc", "-q")

			packs, err := filepath.Glob(filepath.Join(repo.source.Workspace, ".git/objects/pack/*.pack"))
			must(repo.t, err)

			pack := ".git/objects/pack/" + filepath.Base(packs[0])
			link(repo, pack, move(repo, pack))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repo := newWorkspace(t)
			plant(repo)
			repo.git("cat-file", "-e", repo.from) // The agent's Git still finds it.

			_, err := repo.source.Write(context.Background(), repo.from, io.Discard)
			if !errors.Is(err, patch.ErrBadFrom) {
				t.Errorf("got %v", err)
			}

			repo.clean()
		})
	}
}

// Property: from is the full ID of a commit, in either of Git's formats.
func TestFrom(t *testing.T) {
	t.Parallel()

	repo := newWorkspace(t)
	repo.git("tag", "-a", "-m", "tag", "v1")

	for _, from := range []string{
		"", "HEAD", "--output=x", repo.from[:12], repo.from + "\n", strings.ToUpper(repo.from),
		strings.Repeat("1", 40), strings.Repeat("1", 64),
		strings.TrimSpace(repo.git("rev-parse", "HEAD^{tree}")),
		strings.TrimSpace(repo.git("rev-parse", "v1")),
	} {
		_, err := repo.source.Write(context.Background(), from, io.Discard)
		if !errors.Is(err, patch.ErrBadFrom) {
			t.Errorf("%q: %v", from, err)
		}
	}

	repo.clean()

	long := newWorkspace(t, func(w workspace) {
		must(t, os.RemoveAll(filepath.Join(w.source.Workspace, ".git")))
		w.git("init", "-q", "--object-format=sha256")
	})
	long.write("a", "changed\n")

	if got := long.applied(long.patch()); !strings.Contains(got, entryA) {
		t.Errorf("sha256: %s", got)
	}
}

// wrapGit returns a PATH where a shell runs first before each Git.
func wrapGit(t *testing.T, first string) string {
	t.Helper()

	program, err := exec.LookPath("git")
	must(t, err)

	folder := t.TempDir()
	path := filepath.Join(folder, "git")
	must(t, os.WriteFile(path, []byte("#!/bin/sh\n"+first+"\nexec "+program+" \"$@\"\n"), 0o600))
	chmod(t, path, 0o700)

	return folder + ":" + os.Getenv("PATH")
}

// Property: when the time is over while Git looks for the commit, no other Git
// starts, and the commit isn't the reason. Without a submodule, no Git starts
// that changes nothing in the index.
func TestSteps(t *testing.T) {
	repo := newWorkspace(t)
	repo.write("a", "changed\n")

	calls := filepath.Join(t.TempDir(), "calls")
	slow := filepath.Join(filepath.Dir(calls), "slow")

	// The name of the command follows two settings.
	t.Setenv("PATH", wrapGit(t,
		`echo "$5" >>`+calls+`; [ "$5" != cat-file ] || [ ! -e `+slow+` ] || exec sleep 60`))

	_, err := repo.source.Write(context.Background(), repo.from, io.Discard)
	must(t, err)

	steps, err := fs.ReadFile(os.DirFS(filepath.Dir(calls)), "calls")
	must(t, err)

	const list, add = "ls-files", "update-index"

	want := []string{"init", "cat-file", "read-tree", list, "ls-tree", add, list, list, "diff"}
	if got := strings.Fields(string(steps)); !slices.Equal(got, want) {
		t.Errorf("Git ran %q, want %q", got, want)
	}

	must(t, errors.Join(os.Remove(calls), os.WriteFile(slow, nil, 0o600)))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	_, err = repo.source.Write(ctx, repo.from, io.Discard)
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, patch.ErrBadFrom) {
		t.Errorf("got %v", err)
	}

	steps, err = fs.ReadFile(os.DirFS(filepath.Dir(calls)), "calls")
	if err != nil || string(steps) != "init\ncat-file\n" {
		t.Errorf("Git ran %q, %v", steps, err)
	}

	repo.clean()
}

// Property: a patch from the one pack of a copied repository is whole, also for
// a Git that sees another owner everywhere, as root does in a workspace.
func TestPackOfAnotherOwner(t *testing.T) {
	repo := newWorkspace(t)
	repo.git("gc", "-q")
	repo.write("a", "changed\n")

	loose, err := filepath.Glob(filepath.Join(repo.source.Workspace, ".git/objects/??"))
	if err != nil || len(loose) != 0 {
		t.Fatalf("objects outside the pack: %q, %v", loose, err)
	}

	path := os.Getenv("PATH")

	t.Setenv("PATH", wrapGit(t, "export GIT_TEST_ASSUME_DIFFERENT_OWNER=1"))
	// The settings of the user or of the system could trust every folder.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	_, err = run(t, repo.source.Workspace, "status")
	if err == nil {
		t.Error("the agent's Git doesn't mind the owner either, so this shows nothing")
	}

	diff := repo.patch()

	t.Setenv("PATH", path)

	if got := repo.applied(
		diff,
	); !strings.Contains(got, entryA) ||
		!strings.Contains(diff, "+changed") {
		t.Errorf("tree:\n%s\npatch:\n%s", got, diff)
	}
}

// Property: the answer counts each new file that a .gitignore excludes, and Git
// doesn't read a .gitignore or .gitattributes that's a link.
func TestIgnored(t *testing.T) {
	t.Parallel()

	repo := newWorkspace(t)
	repo.write(ignoreFile, "out/\n*.log\n")
	repo.write("out/1", "")
	repo.write("out/deep/2", "")
	repo.write("x.log", "")
	repo.write(newName, "")

	diff, left := repo.patchAndLeft()
	if left.Ignored != 3 || strings.Contains(diff, "b/out/") || !strings.Contains(diff, "b/new") {
		t.Errorf("%d files ignored, patch:\n%s", left.Ignored, diff)
	}

	outside := filepath.Join(t.TempDir(), "outside")
	must(t, os.WriteFile(outside, []byte("* binary\nnew\n"), 0o600))

	for _, name := range []string{ignoreFile, ".gitattributes"} {
		repo.write(name, "")
		must(t, os.Remove(filepath.Join(repo.source.Workspace, name)))
		must(t, os.Symlink(outside, filepath.Join(repo.source.Workspace, name)))
	}

	repo.write(newName, "text\n")

	diff, left = repo.patchAndLeft()
	if left.Ignored != 0 || !strings.Contains(diff, "+text") {
		t.Errorf("%d files ignored, patch:\n%s", left.Ignored, diff)
	}
}

type full struct{}

func (full) Write([]byte) (int, error) { return 0, io.ErrShortWrite }

// Property: by its time limit the call ends, also when Git waits for a pipe of
// the agent's, and after each failure the temporary folder is gone.
func TestEnds(t *testing.T) {
	t.Parallel()

	repo := newWorkspace(t)
	repo.write("a", "changed\n")

	// Git can die of the broken pipe before the writer's own error is back.
	_, err := repo.source.Write(context.Background(), repo.from, full{})
	if err == nil {
		t.Error("a writer that fails: no error")
	}

	repo.clean()
	must(t, unix.Mkfifo(filepath.Join(repo.source.Workspace, ignoreFile), 0o600))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	began := time.Now()

	_, err = repo.source.Write(ctx, repo.from, io.Discard)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(began) > 30*time.Second {
		t.Errorf("after %v: %v", time.Since(began), err)
	}

	repo.clean()
}
