// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/kb"
	model "go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

const (
	docs   = "docs/src/content/docs/"
	source = docs + "source.md"
	record = "docs/src/systems/example.yaml"
	large  = docs + "large.md"
	bad    = docs + "bad.mdx"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()

	//nolint:gosec // The test runs fixed Git operations in a temporary repository.
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s: %v", args, out, err)
	}

	return strings.TrimSpace(string(out))
}

func write(t *testing.T, root, name, content string) {
	t.Helper()

	file := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func repository(t *testing.T) string {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("fixture uses Git symlinks and Unix file permissions")
	}

	root := t.TempDir()
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "GIT_") {
			t.Setenv(key, "")
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
		}
	}

	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_TEMPLATE_DIR", t.TempDir())
	git(t, root, "init", "-q")
	git(t, root, "config", "user.name", "Test")
	git(t, root, "config", "user.email", "test@example.invalid")

	return root
}

func fixture(t *testing.T) string {
	t.Helper()
	root := repository(t)

	write(t, root, source, "---\ntitle: Old\n---\n")
	write(t, root, record, "---\ntype: System\n")
	write(t, root, "docs/src/systems/config.yaml", "enabled: true\n")
	write(t, root, docs+"_ignored.md", "invalid")
	write(t, root, "docs/src/systems/_ignored.yaml", "type: System\n")
	write(t, root, "docs/src/pages/index.astro", "")
	write(t, root, "docs/src/pages/systems/[id].astro", "")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "base")

	base := git(t, root, "rev-parse", "HEAD")
	git(t, root, "checkout", "-qb", "upstream")
	write(t, root, docs+"new.md", "---\ntitle: New\n---\n")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "upstream")
	git(t, root, "checkout", "--detach", base)

	write(t, root, source, "---\ntitle: Staged\n---\n")
	git(t, root, "add", ".")
	write(t, root, source, "---\ntitle: Disk\n---\n[home](/) [system](/systems/example/) [broken](missing.md)\n")
	write(t, root, large, strings.Repeat("x", (1<<20)+1))
	write(t, root, bad, "invalid")

	return root
}

func requirePage(t *testing.T, corpus *model.Corpus, name string) *model.Page {
	t.Helper()

	page := corpus.At(name)
	if page == nil {
		t.Fatalf("missing page %s", name)

		return new(model.Page)
	}

	return page
}

//nolint:paralleltest // Git configuration is isolated through the environment.
func TestLoad(t *testing.T) {
	root := fixture(t)
	report, now, before, err := kb.Load(t.Context(), filepath.Join(root, "docs"), "upstream", false, nil)
	if err != nil || now == nil || before == nil {
		t.Fatalf("load: %v", err)

		return
	}

	if report.Pages != 4 || len(before.Pages) != 2 || before.At(docs+"new.md") != nil {
		t.Fatalf("pages: %d, base: %+v", report.Pages, before)
	}

	parsed := requirePage(t, now, record)
	span := parsed.Place("type")
	if string(parsed.Source[span.Start:span.End]) != "System" || parsed.Type() != "System" {
		t.Fatalf("record: %+v", parsed)
	}

	if len(report.Findings) != 3 || report.Findings[0].Rule != "page.unreadable" ||
		report.Findings[0].Page != bad || report.Findings[2].Rule != "link.broken" ||
		!slices.ContainsFunc(report.Findings, func(finding kblint.Finding) bool {
			return finding.Page == large && finding.Rule == "page.unreadable" && strings.Contains(finding.Message, "1 MiB")
		}) || len(requirePage(t, now, large).Source) != 0 {
		t.Fatalf("findings: %+v", report.Findings)
	}

	checkStagedAndErrors(t, root)
}

func checkStagedAndErrors(t *testing.T, root string) {
	t.Helper()

	report, now, before, err := kb.Load(t.Context(), root, "", true, []string{source})
	if err != nil || now == nil || before != nil || len(report.Findings) != 0 || requirePage(t, now, source).Data["title"] != "Staged" {
		t.Fatalf("staged: %+v, %v", report, err)
	}

	file := filepath.Join(root, bad)
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}

	if _, err := os.ReadFile(file); err != nil {
		report, _, _, err = kb.Load(t.Context(), root, "", false, []string{bad, source})
		if err != nil || len(report.Findings) != 2 || report.Findings[0].Rule != "page.unreadable" ||
			!strings.Contains(report.Findings[0].Message, "permission denied") || report.Findings[1].Rule != "link.broken" {
			t.Fatalf("read failure: %+v, %v", report, err)
		}
	}

	for _, input := range []struct{ base, page, want string }{
		{"absent-commit", source, "fetch the commit"},
		{"", docs + "absent.md", "absent.md"},
	} {
		_, _, _, err := kb.Load(t.Context(), root, input.base, false, []string{input.page})
		if err == nil || !strings.Contains(err.Error(), input.want) {
			t.Fatalf("error: %v", err)
		}
	}
}

//nolint:paralleltest // Git configuration is isolated through the environment.
func TestHookAndNonregularFiles(t *testing.T) {
	root := repository(t)
	write(t, root, source, "---\ntitle: Old\n---\n")
	if err := os.Symlink("source.md", filepath.Join(root, docs+"alias.md")); err != nil {
		t.Skipf("symlink: %v", err)
	}

	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "base")
	id := git(t, root, "rev-parse", "HEAD")
	git(t, root, "update-index", "--add", "--cacheinfo", "160000,"+id+","+docs+"module.md")
	git(t, root, "commit", "-qm", "gitlink")
	linked := filepath.Join(t.TempDir(), "linked")
	git(t, root, "worktree", "add", "--detach", linked)
	index := git(t, linked, "rev-parse", "--path-format=absolute", "--git-path", "index")
	alternate := filepath.Join(t.TempDir(), "index")
	data, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(alternate, data, 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("GIT_INDEX_FILE", alternate)
	write(t, linked, source, "---\ntitle: Alternate\n---\n")
	git(t, linked, "add", source)
	t.Setenv("GIT_DIR", filepath.Join(root, ".git"))

	for _, staged := range []bool{false, true} {
		report, now, before, err := kb.Load(t.Context(), filepath.Join(linked, "docs"), "HEAD", staged, nil)
		if err != nil || now == nil || before == nil || report.Pages != 1 || len(before.Pages) != 1 ||
			len(report.Findings) != 0 || requirePage(t, now, source).Data["title"] != "Alternate" {
			t.Fatalf("hook staged=%v: %+v, %v", staged, report, err)
		}
	}
}
