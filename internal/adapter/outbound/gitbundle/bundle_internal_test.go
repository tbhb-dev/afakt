// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitbundle

import (
	"bytes"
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

			shallow, shared := filepath.Join(dir, "shallow"), filepath.Join(dir, "shared")
			linked, replaced := filepath.Join(dir, "linked"), filepath.Join(dir, "replaced")

			do(t, src, "clone", "-q", "--depth", "1", "file://"+src, shallow)
			do(t, src, "clone", "-q", "-s", src, shared)
			do(t, src, "worktree", "add", "-q", "-b", "other", linked)
			do(t, src, "clone", "-q", "file://"+src, replaced)
			do(t, replaced, "replace", "HEAD", do(t, replaced, "rev-parse", "HEAD~1"))

			for name, folder := range map[string]string{
				"normal": src, "shallow": shallow, "shared": shared,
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

func checkBundleFolder(t *testing.T, format, folder, commit string) {
	t.Helper()

	wantC := do(t, folder, "--no-replace-objects", "rev-parse", "HEAD")
	wantT := do(t, folder, "--no-replace-objects", "rev-parse", "HEAD^{tree}")

	bundle, err := makeBundle(t.Context(), folder, commit)
	if err != nil || bundle == nil {
		t.Fatal(err)

		return
	}

	dest, hdr := unpack(t, bundle, format)
	if bundle.file.Close() != nil {
		t.Fatal("close failed")
	}

	meta := do(t, dest, "show", "-s", "--format=%P|%an <%ae>|%at|%ct", bundle.Commit)
	if bundle.Source != wantC || bundle.Format != format ||
		do(t, dest, "rev-parse", bundle.Commit+"^{tree}") != wantT ||
		meta != "|"+author+" <"+email+">|0|0" ||
		!strings.Contains(hdr, bundle.Commit+" refs/heads/"+Branch) ||
		!slices.Equal(bundle.Submodules, []string{"third_party/lib"}) {
		t.Errorf("%+v meta=%q hdr=%q", bundle, meta, hdr)
	}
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

	secs := []string{testAuthor, testEmail, testBranch} //nolint:prealloc // Small test slice.
	// The history comes first, because a later commit would take what's staged.
	for _, place := range []string{
		"ignored", "branch", "reset", "older", "untracked", "staged", "config", "stash",
	} {
		secs = append(secs, plantSecret(t, planted, place))
	}

	checkSecretsBundle(t, planted, secs)

	root, dir := repository(t, "sha1"), t.TempDir()
	write(t, filepath.Join(root, "old"), "OLD_HISTORY_SECRET")
	do(t, root, "add", "old")
	commitAs(t, root, testAuthor, testEmail, "@1000 +0000", "old")
	do(t, root, "rm", "-q", "old")
	do(t, root, "commit", "-q", "-m", "clean")

	hist, dest := filepath.Join(dir, "h.bundle"), filepath.Join(dir, "d")
	do(t, root, "bundle", "create", "-q", hist, "HEAD")
	do(t, root, "init", "-q", "--bare", dest)
	do(t, dest, "bundle", "unbundle", hist)

	if all := do(t, dest, "cat-file", "--batch-all-objects", "--batch"); !strings.Contains(
		all, "OLD_HISTORY_SECRET",
	) || !strings.Contains(all, testAuthor) {
		t.Fatal("control bundle missing secret or author")
	}
}

func checkSecretsBundle(t *testing.T, root string, secs []string) {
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

	if do(t, dest, "rev-list", "--count", bundle.Commit) != "1" ||
		slices.ContainsFunc(secs, func(sec string) bool { return strings.Contains(all, sec) }) {
		t.Fatalf("bundle leaked secret or wrong commit count in %q", hdr)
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
	for _, commit := range []string{"", do(t, repo, "rev-parse", "HEAD"), strings.Repeat("a", 40)} {
		bundle, err := makeBundle(t.Context(), repo, commit)
		if bundle != nil {
			_ = bundle.file.Close()
		}

		checkRepositoryFiles(t, repo, before)

		if err == nil || read(ran) != "" {
			t.Fatalf("makeBundle of %q: err=%v ran=%q", commit, err, read(ran))
		}
	}

	if _, _ = plain(t, repo, "cat-file", "-p", blob); read(ran) == "" {
		t.Fatal("control cat-file did not start the promisor remote")
	}
}
