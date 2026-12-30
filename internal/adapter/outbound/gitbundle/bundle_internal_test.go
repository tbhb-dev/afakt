// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitbundle

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	testAuthor = "SecretAuthorZyx"
	testEmail  = "secretauthor@example.invalid"
	testBranch = "secret-br-zyx"
)

func commitAs(t *testing.T, root, name, mail, stamp, msg string) {
	t.Helper()

	out, err := plainWith(t, root, []string{
		"GIT_AUTHOR_NAME=" + name, "GIT_AUTHOR_EMAIL=" + mail, "GIT_AUTHOR_DATE=" + stamp,
		"GIT_COMMITTER_NAME=" + name, "GIT_COMMITTER_EMAIL=" + mail, "GIT_COMMITTER_DATE=" + stamp,
	}, "commit", "-q", "-m", msg)
	if err != nil {
		t.Fatalf("git commit: %s: %v", out, err)
	}
}

func commitFile(t *testing.T, root, name, body string) {
	t.Helper()
	write(t, filepath.Join(root, name), body)
	do(t, root, "add", name)
	do(t, root, "commit", "-q", "-m", body)
}

func unpack(t *testing.T, bundle *packed, format string) (string, string) {
	t.Helper()

	data, err := io.ReadAll(bundle.file)
	hdr, _, ok := bytes.Cut(data, []byte("\n\n"))

	if err != nil || int64(len(data)) != bundle.Size || !ok {
		t.Fatalf("unpack: %d of %d, ok=%v, %v", len(data), bundle.Size, ok, err)
	}

	file, dest := filepath.Join(t.TempDir(), "c.bundle"), t.TempDir()
	write(t, file, string(data))
	do(t, dest, "init", "-q", "--bare", "--object-format="+format)
	do(t, dest, "bundle", "unbundle", file)

	return dest, string(hdr)
}

func TestBundle(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	for _, format := range []string{"sha1", "sha256"} { //nolint:paralleltest // Sets HOME.
		t.Run(format, func(t *testing.T) {
			sub, src, dir := repository(t, format), repository(t, format), t.TempDir()
			write(t, filepath.Join(src, "prog"), "#!/bin/sh\necho hi\n")

			err := os.Symlink("prog", filepath.Join(src, "link"))
			if err != nil {
				t.Fatal(err)
			}

			do(t, src, "add", "prog", "link")
			do(t, src, "update-index", "--add", "--cacheinfo",
				"160000,"+do(t, sub, "rev-parse", "HEAD")+",third_party/lib")
			commitAs(t, src, "a", "a@b.invalid", "@0 +0000", "zero")
			do(t, src, "config", "uploadpack.allowAnySHA1InWant", "true")

			shared := filepath.Join(dir, "shared")
			linked, replaced := filepath.Join(dir, "linked"), filepath.Join(dir, "replaced")

			do(t, src, "clone", "-q", "-s", src, shared)
			do(t, src, "worktree", "add", "-q", "-b", "other", linked)
			do(t, src, "clone", "-q", "file://"+src, replaced)
			do(t, replaced, "replace", "HEAD", do(t, replaced, "rev-parse", "HEAD~1"))

			for name, folder := range map[string]string{
				"normal": src, "shared": shared,
				"linked": linked, "replaced": replaced,
			} {
				commit := do(t, folder, "--no-replace-objects", "rev-parse", "HEAD")

				t.Run(name, func(t *testing.T) {
					checkBundleFolder(t, format, folder, "")
					checkBundleFolder(t, format, folder, commit)
				})
			}
		})
	}
}

// history is what a repository has of a commit, without replacement objects.
func history(t *testing.T, folder, commit string) string {
	t.Helper()

	const fields = "--format=%T|%P|%an <%ae>|%at|%ct"

	return do(t, folder, "--no-replace-objects", "rev-list", commit) + "\n" +
		do(t, folder, "--no-replace-objects", "show", "-s", fields, commit)
}

func checkBundleFolder(t *testing.T, format, folder, commit string) {
	t.Helper()

	head := do(t, folder, "--no-replace-objects", "rev-parse", "HEAD")

	bundle, err := makeBundle(t.Context(), folder, commit)
	if err != nil || bundle == nil {
		t.Fatal(err)

		return
	}

	dest, hdr := unpack(t, bundle, format)
	if bundle.file.Close() != nil {
		t.Fatal("close failed")
	}

	if bundle.Source != head || bundle.Commit != head || bundle.Format != format ||
		history(t, dest, bundle.Commit) != history(t, folder, head) ||
		!strings.Contains(hdr, head+" "+ref) ||
		!slices.Equal(bundle.Submodules, []string{"third_party/lib"}) {
		t.Errorf("%+v hdr=%q", bundle, hdr)
	}
}

// Safety: a repository without its whole history gives no part of it, and Git asks no
// remote for the rest.
func TestShallowRepository(t *testing.T) {
	src, dir := repository(t, "sha1"), t.TempDir()
	commitFile(t, src, "a", "hello\n")

	repo, ran, mark := filepath.Join(dir, "s"), filepath.Join(dir, "r"), filepath.Join(dir, "m")
	do(t, dir, "clone", "-q", "--depth", "1", "file://"+src, repo)
	write(t, mark, "#!/bin/sh\necho ran >>'"+ran+"'\n")
	do(t, repo, "config", "protocol.ext.allow", "always")
	do(t, repo, "config", "remote.origin.url", "ext::"+mark)

	before, temp := repositoryFiles(t, repo), t.TempDir()
	t.Setenv("TMPDIR", temp)

	bundle, err := makeBundle(t.Context(), repo, "")
	left, readErr := os.ReadDir(temp)

	if bundle != nil || !errors.Is(err, errIncomplete) || read(ran) != "" || readErr != nil ||
		len(left) != 0 {
		t.Fatalf("bundle=%v err=%v ran=%q left=%v %v", bundle, err, read(ran), left, readErr)
	}

	for _, want := range []string{"shallow or incomplete", "git fetch --unshallow"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error lacks %q: %v", want, err)
		}
	}

	checkRepositoryFiles(t, repo, before)
}

func plantSecret(t *testing.T, root, place string) string {
	t.Helper()

	sec := "SECRET_" + place + "_99"
	stage := func(name string) { write(t, filepath.Join(root, name), sec); do(t, root, "add", name) }

	switch place {
	case "ignored":
		commitFile(t, root, ".gitignore", "ig\n")
		write(t, filepath.Join(root, "ig"), sec)
	case "untracked":
		write(t, filepath.Join(root, "un"), sec)
	case "staged":
		stage("st")
	case "config":
		do(t, root, "config", "local.secret", sec)
	case "stash":
		stage("sh")
		do(t, root, "stash", "push", "-q", "-m", sec, "--", "sh")
	case "branch":
		do(t, root, "checkout", "-q", "-b", "other")
		commitFile(t, root, "br", sec)
		do(t, root, "checkout", "-q", testBranch)
	case "reset":
		commitFile(t, root, "rs", sec)
		do(t, root, "reset", "-q", "--hard", "HEAD~1")
	case "older":
		commitFile(t, root, "ol", sec)
		do(t, root, "rm", "-q", "ol")
		do(t, root, "commit", "-q", "-m", "drop")
	}

	return sec
}

func TestSecretsStay(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	planted := repository(t, "sha1")
	do(t, planted, "checkout", "-q", "-b", testBranch)
	write(t, filepath.Join(planted, "ok"), "public\n")
	do(t, planted, "add", "ok")
	commitAs(t, planted, testAuthor, testEmail, "@1000 +0000", "ok")

	secs := []string{testBranch} //nolint:prealloc // Small test slice.
	// The history comes first, because a later commit would take what's staged. The file
	// and the message of "older" stay in an earlier commit.
	older := plantSecret(t, planted, "older")
	for _, place := range []string{
		"ignored", "branch", "reset", "untracked", "staged", "config", "stash",
	} {
		secs = append(secs, plantSecret(t, planted, place))
	}

	checkSecretsBundle(t, planted, secs, []string{testAuthor, testEmail, older})
}

func checkSecretsBundle(t *testing.T, root string, secs, along []string) {
	t.Helper()

	before := repositoryFiles(t, root)

	bundle, err := makeBundle(t.Context(), root, "")
	if err != nil || bundle == nil {
		t.Fatalf("makeBundle: %v", err)

		return
	}

	dest, hdr := unpack(t, bundle, "sha1")
	_ = bundle.file.Close()

	checkRepositoryFiles(t, root, before)

	all := hdr + "\n" + do(t, dest, "cat-file", "--batch-all-objects", "--batch")
	has := func(sec string) bool { return strings.Contains(all, sec) }
	lacks := func(sec string) bool { return !has(sec) }

	if strings.Count(hdr, " refs/") != 1 || slices.ContainsFunc(secs, has) ||
		slices.ContainsFunc(along, lacks) {
		t.Fatalf("bundle leaked a secret or lost the history in %q", hdr)
	}
}

// A caller compares the reader with nil, so a refusal gives a plain one.
func TestRefusalWithoutReader(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	info, reader, err := Repository{}.Bundle(t.Context(), t.TempDir(), "")
	if err == nil || reader != nil || info.Size != 0 {
		t.Errorf("a folder without a repository: got %+v, %v, %v", info, reader, err)
	}
}

func TestMissingObject(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	src, dir := repository(t, "sha1"), t.TempDir()
	commitFile(t, src, "a", "hello\n")
	blob := do(t, src, "rev-parse", "HEAD:a")
	do(t, src, "config", "uploadpack.allowFilter", "true")
	do(t, src, "config", "uploadpack.allowAnySHA1InWant", "true")

	repo, ran, mark := filepath.Join(dir, "p"), filepath.Join(dir, "r"), filepath.Join(dir, "m")
	do(t, dir, "clone", "-q", "--no-checkout", "--filter=blob:none", "file://"+src, repo)
	write(t, mark, "#!/bin/sh\necho ran >>'"+ran+"'\n")
	do(t, repo, "config", "protocol.ext.allow", "always")
	do(t, repo, "config", "remote.origin.url", "ext::"+mark)

	before := repositoryFiles(t, repo)

	// The last one isn't in the repository at all.
	for commit, want := range map[string]error{
		"": errIncomplete, do(t, repo, "rev-parse", "HEAD"): errIncomplete,
		strings.Repeat("a", 40): errNotCommit,
	} {
		bundle, err := makeBundle(t.Context(), repo, commit)
		if bundle != nil {
			_ = bundle.file.Close()
		}

		checkRepositoryFiles(t, repo, before)

		if !errors.Is(err, want) || read(ran) != "" {
			t.Fatalf("makeBundle of %q: err=%v ran=%q", commit, err, read(ran))
		}
	}

	if _, _ = plain(t, repo, "cat-file", "-p", blob); read(ran) == "" {
		t.Fatal("control cat-file did not start the promisor remote")
	}
}
