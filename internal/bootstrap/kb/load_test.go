// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/kb"
	model "go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

const (
	docs       = "docs/src/content/docs/"
	source     = docs + "source.md"
	record     = "docs/src/systems/example.yaml"
	large      = docs + "large.md"
	bad        = docs + "bad.mdx"
	unreadable = "page.unreadable"
	brokenLink = "link.broken"
)

var _ error = syscall.Errno(0)

// schemas is a tree with the least that every view needs.
//
//go:embed testdata/schemas
var schemas embed.FS

func writeSchemas(t *testing.T, root string) {
	t.Helper()

	tree, err := fs.Sub(schemas, "testdata/schemas")
	if err != nil {
		t.Fatal(err)
	}

	err = os.CopyFS(root, tree)
	if err != nil {
		t.Fatal(err)
	}
}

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

	err := os.MkdirAll(filepath.Dir(file), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // Each test names its own files.
	err = os.WriteFile(file, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func repository(t *testing.T) string {
	t.Helper()

	root := t.TempDir()

	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "GIT_") {
			t.Setenv(key, "")

			err := os.Unsetenv(key)
			if err != nil {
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

	writeSchemas(t, root)
	write(t, root, source, "---\ntype: Guide\ntitle: Old\n---\n")
	write(t, root, record, "---\ntype: System\n")
	write(t, root, "docs/src/records/config.yaml", "enabled: true\n")
	write(t, root, "docs/src/records/list.yaml", "- item\n")
	write(t, root, docs+"_ignored.md", "invalid")
	write(t, root, "docs/src/systems/_ignored.yaml", "type: System\n")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "base")

	base := git(t, root, "rev-parse", "HEAD")
	git(t, root, "checkout", "-qb", "upstream")
	write(t, root, docs+"new.md", "---\ntype: Guide\ntitle: New\n---\n")
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "upstream")
	git(t, root, "checkout", "--detach", base)

	write(t, root, source, "---\ntype: Guide\ntitle: Staged\n---\n")
	git(t, root, "add", ".")
	write(t, root, source, "---\ntype: Guide\ntitle: Disk\n---\n[broken](missing.md)\n")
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
func TestCitationSnapshots(t *testing.T) {
	root := repository(t)
	writeSchemas(t, root)
	write(t, root, source, "---\ntype: Guide\n---\nSee `topic-001`.\n")

	const (
		topic   = "docs/src/rules/topic.yaml"
		active  = "type: Rules\nx-afakt-rules-status: approved\nx-afakt-rules: {topic-001: {}}\n"
		retired = "type: Rules\nx-afakt-rules-status: retired\nx-afakt-retired-rules: [topic-001]\n"
	)

	write(t, root, topic, active)
	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "active")
	write(t, root, topic, retired)
	git(t, root, "add", topic)
	write(t, root, topic, active)

	for _, staged := range []bool{false, true, false} {
		report, _, base, err := kb.Load(t.Context(), root, "", "HEAD", staged, []string{topic}, nil)
		if err != nil || base == nil {
			t.Fatalf("load: %v", err)

			return
		}

		if requirePage(t, base, topic).Status() != "approved" {
			t.Fatal("the base topic changed")
		}

		want := map[string]kblint.Name{}
		if staged {
			want[source] = "rule.invalid-citation"
		}

		checkFindings(t, report, want)
	}
}

//nolint:paralleltest // Git configuration is isolated through the environment.
func TestLoad(t *testing.T) {
	root := fixture(t)

	dir := filepath.Join(root, "docs")

	report, now, before, err := kb.Load(t.Context(), dir, "", "upstream", false, nil, nil)
	if err != nil || now == nil || before == nil {
		t.Fatalf("load: %v", err)

		return
	}

	if report.Pages != 5 || len(before.Pages) != 3 {
		t.Fatalf("pages: %d, base: %+v", report.Pages, before)
	}

	parsed := requirePage(t, now, record)

	span := parsed.Place("type")
	if string(parsed.Source[span.Start:span.End]) != "System" || parsed.Type() != "System" {
		t.Fatalf("record: %+v", parsed)
	}

	checkReuseAndCancel(t, dir, now, before, parsed)

	want := map[string]kblint.Name{bad: unreadable, large: unreadable, source: brokenLink}
	checkFindings(t, report, want)

	if !strings.Contains(report.Findings[1].Message, "1 MiB") ||
		len(requirePage(t, now, large).Source) != 0 {
		t.Fatalf("oversized page: %+v", report.Findings)
	}

	checkStagedAndErrors(t, root)
	checkReadFailure(t, root)
}

func checkReuseAndCancel(t *testing.T, dir string, now, before *model.Corpus, parsed *model.Page) {
	t.Helper()

	unchanged := requirePage(t, before, record)
	if unchanged == parsed || &unchanged.Source[0] != &parsed.Source[0] {
		t.Fatal("expected two pages with the same contents for an unchanged file")
	}

	if string(requirePage(t, before, source).Source) == string(requirePage(t, now, source).Source) {
		t.Fatal("expected the base's contents of a changed page")
	}

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	_, got, _, err := kb.Load(cancelled, dir, "", "upstream", false, nil, nil)
	if got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled load = %v, %v; want nil, context.Canceled", got, err)
	}
}

func TestDirectory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", t.TempDir())

	const nested = "docs/src/requirements/team/item.yaml"

	writeSchemas(t, root)
	write(t, root, source, "---\ntype: Guide\ntitle: Test\n---\n[bad](missing.md)\n")
	write(t, root, nested, "type: [")
	write(t, root, "docs/src/requirements/empty.yaml", "")
	write(t, root, record, "name: Untyped\n")
	write(t, root, "docs/src/systems/list.yaml", "- item\n")
	write(t, root, "docs/src/records/config.yaml", "[")
	write(t, root, docs+"_ignored.md", "invalid")
	write(t, root, "docs/src/systems/_ignored.yaml", "type: System\n")

	linked := filepath.Join(t.TempDir(), "tree")
	symlink(t, root, linked)
	dir := filepath.Join(linked, "docs")

	report, now, before, err := kb.Load(t.Context(), dir, "..", "", false, nil, nil)
	if err != nil || now == nil || before != nil || report.Pages != 6 ||
		len(report.Skipped) != 1 || report.Skipped[0] != kblint.BaseScope {
		t.Fatalf("directory load: %+v, %v", report, err)

		return
	}

	checkFindings(
		t,
		report,
		map[string]kblint.Name{
			source:                             brokenLink,
			record:                             "page.missing-key",
			"docs/src/systems/list.yaml":       unreadable,
			nested:                             unreadable,
			"docs/src/requirements/empty.yaml": unreadable,
		},
	)
	requirePage(t, now, record)
	checkDirectorySelection(t, root, dir, nested)
}

func checkDirectorySelection(t *testing.T, root, dir, nested string) {
	t.Helper()

	report, _, _, err := kb.Load(
		t.Context(),
		dir,
		"..",
		"",
		false,
		[]string{"src/requirements/team/item.yaml"},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	checkFindings(t, report, map[string]kblint.Name{nested: unreadable})

	for _, page := range []string{"../absent.md", "../../outside.md"} {
		_, _, _, err := kb.Load(t.Context(), dir, "..", "", false, []string{page}, nil)
		if err == nil {
			t.Fatalf("accepted %s", page)
		}
	}

	empty := t.TempDir()

	_, now, _, err := kb.Load(t.Context(), root, empty, "", false, nil, nil)
	if now != nil || err == nil || !strings.Contains(err.Error(), filepath.Base(empty)) {
		t.Fatalf("empty root: %v", err)
	}
}

func checkFindings(t *testing.T, report kblint.Report, want map[string]kblint.Name) {
	t.Helper()

	if len(report.Findings) != len(want) {
		t.Fatalf("findings: %+v; want %v", report.Findings, want)
	}

	for _, finding := range report.Findings {
		if want[finding.Page] != finding.Rule {
			t.Fatalf("unexpected finding: %+v", finding)
		}

		delete(want, finding.Page)
	}
}

func checkStagedAndErrors(t *testing.T, root string) {
	t.Helper()

	report, now, before, err := kb.Load(t.Context(), root, "", "", true, []string{source}, nil)
	if err != nil || now == nil || before != nil || len(report.Findings) != 0 ||
		requirePage(t, now, source).Data["title"] != "Staged" {
		t.Fatalf("staged: %+v, %v", report, err)
	}

	for _, input := range []struct{ base, page, want string }{
		{"absent-commit", source, `absent-commit" (it may be missing from this clone; fetch the commit`},
		{"upstream", docs + "absent.md", "absent.md"},
	} {
		_, _, _, err := kb.Load(t.Context(), root, "", input.base, false, []string{input.page}, nil)
		if err == nil || !strings.Contains(err.Error(), input.want) {
			t.Fatalf("error: %v", err)
		}
	}
}

func checkReadFailure(t *testing.T, root string) {
	t.Helper()

	file := filepath.Join(root, bad)

	err := os.Chmod(file, 0)
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // The path is a file in this test's temporary repository.
	_, err = os.ReadFile(file)
	if err != nil {
		report, _, _, err := kb.Load(t.Context(), root, "", "", false, []string{bad, source}, nil)
		if err != nil {
			t.Fatal(err)
		}

		checkFindings(t, report, map[string]kblint.Name{bad: unreadable, source: brokenLink})

		if !strings.Contains(report.Findings[0].Message, "permission denied") {
			t.Fatalf("unexpected read error: %+v", report.Findings)
		}
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()

	const privilegeNotHeld = syscall.Errno(1314) // Windows ERROR_PRIVILEGE_NOT_HELD.

	err := os.Symlink(target, link)
	if runtime.GOOS == "windows" && (errors.Is(err, os.ErrPermission) ||
		errors.Is(err, privilegeNotHeld)) {
		t.Skipf("symlink: %v", err)
	}

	if err != nil {
		t.Fatal(err)
	}
}

//nolint:paralleltest // Git configuration is isolated through the environment.
func TestNamedPages(t *testing.T) {
	root := fixture(t)
	checkNamedPages(t, root)
	checkOutsidePage(t, root)
	checkDeletedPage(t, root)
}

//nolint:paralleltest // Git configuration is isolated through the environment.
func TestNamedPagesThroughSymlink(t *testing.T) {
	root := fixture(t)
	linked := filepath.Join(t.TempDir(), "checkout")
	symlink(t, root, linked)
	checkNamedPages(t, linked)
	checkOutsidePage(t, linked)
	checkDeletedPage(t, linked)
}

func checkNamedPages(t *testing.T, root string) {
	t.Helper()

	for _, folder := range []string{".", "docs"} {
		dir := filepath.Join(root, folder)
		absolute := filepath.Join(root, source)

		relative, err := filepath.Rel(dir, absolute)
		if err != nil {
			t.Fatal(err)
		}

		for _, page := range []string{relative, absolute} {
			report, _, _, err := kb.Load(
				t.Context(), dir, "", "upstream", false, []string{page}, nil,
			)
			if err != nil {
				t.Fatalf("%s, %s: %v", dir, page, err)
			}

			checkFindings(t, report, map[string]kblint.Name{source: brokenLink})
		}
	}
}

func checkOutsidePage(t *testing.T, root string) {
	t.Helper()

	outside := filepath.Join(t.TempDir(), "outside.md")

	_, now, _, err := kb.Load(t.Context(), root, "", "upstream", false, []string{outside}, nil)
	if err == nil || now != nil || !strings.Contains(err.Error(), "outside the repository") ||
		!strings.Contains(err.Error(), strconv.Quote(outside)) {
		t.Fatalf("outside page: %v", err)
	}
}

func checkDeletedPage(t *testing.T, root string) {
	t.Helper()

	err := os.RemoveAll(filepath.Join(root, "docs", "src", "content"))
	if err != nil {
		t.Fatal(err)
	}

	_, now, before, err := kb.Load(
		t.Context(), root, "", "upstream", false, []string{filepath.Join(root, source)}, nil,
	)
	if err != nil || now == nil || before == nil || now.At(source) != nil ||
		before.At(source) == nil {
		t.Fatalf("deleted page: %v", err)
	}
}

func TestHookAndNonregularFiles(t *testing.T) {
	root := repository(t)
	writeSchemas(t, root)
	write(t, root, source, "---\ntype: Guide\ntitle: Old\n---\n")

	symlink(t, "source.md", filepath.Join(root, docs+"alias.md"))

	git(t, root, "add", ".")
	git(t, root, "commit", "-qm", "base")
	id := git(t, root, "rev-parse", "HEAD")
	git(t, root, "update-index", "--add", "--cacheinfo", "160000,"+id+","+docs+"module.md")
	git(t, root, "commit", "-qm", "gitlink")
	linked := filepath.Join(t.TempDir(), "linked")
	git(t, root, "worktree", "add", "--detach", linked)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(t.TempDir(), "index"))
	git(t, linked, "read-tree", "HEAD")
	write(t, linked, source, "---\ntype: Guide\ntitle: Alternate\n---\n")
	git(t, linked, "add", source)
	t.Setenv("GIT_DIR", filepath.Join(root, ".git"))

	dir := filepath.Join(linked, "docs")
	for _, staged := range []bool{false, true} {
		report, now, before, err := kb.Load(t.Context(), dir, "", "HEAD", staged, nil, nil)
		if err != nil || now == nil || before == nil || report.Pages != 1 ||
			len(before.Pages) != 1 ||
			len(report.Findings) != 0 ||
			requirePage(t, now, source).Data["title"] != "Alternate" {
			t.Fatalf("hook staged=%v: %+v, %v", staged, report, err)
		}
	}
}
