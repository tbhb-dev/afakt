// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package lintpackages_test

import (
	"io"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/lintpackages"
)

const (
	goMod       = "go.mod"
	moduleBazel = "MODULE.bazel"

	module = `module example.com/repo

go 1.27.0

toolchain go1.27.5

require (
	example.com/dep v1.0.0
	example.com/dep2 v1.0.0
)

require (
	example.com/ind v0.4.0 // indirect
)
`

	statements = `module(name = "repo")

bazel_dep(name = "aspect_rules_js", version = "3.5.0")
bazel_dep(name = "rules_go", version = "0.65.0")

go_sdk = use_extension("@rules_go//go:extensions.bzl", "go_sdk")
go_sdk.from_file(go_mod = "//:go.mod")

http_archive(
    name = "afakt_rules_golangci_lint_linux_x86_64",
    build_file_content = """
exports = 1
""",
    url = "https://example.com/2.16.0.tar.gz",
)
`
)

// moduleCases change go.mod.
func moduleCases() map[string]selection {
	return map[string]selection{
		"a new module and its importer": {files{
			goMod:    module + "require example.com/new/v5 v5.4.0\n",
			"c/c.go": "package c\n\nimport \"example.com/new/v5\"\n", "c/BUILD.bazel": "",
		}, "only:,c"},
		"a new module": {
			files{goMod: module + "require example.com/new v0.1.0\n"},
			onlyRoot,
		},
		"a vendored importer": {
			files{goMod: strings.Replace(module, "ind v0.4.0", "ind v0.5.0", 1)},
			onlyRoot,
		},
		"a new version": {
			files{goMod: strings.Replace(module, "dep v1.0.0", "dep v1.1.0", 1)},
			"only:,a",
		},
		"a named import": {
			files{goMod: strings.Replace(module, "dep2 v1.0.0", "dep2 v1.1.0", 1)},
			"only:,b",
		},
		"an indirect module that turns direct": {
			files{goMod: strings.Replace(module, " // indirect", "", 1)}, onlyRoot,
		},
		"a replaced module": {
			files{goMod: module + "replace example.com/dep => ../dep\n"}, "only:,a",
		},
		"an excluded version": {
			files{goMod: module + "exclude example.com/dep2 v1.2.0\n"}, "only:,b",
		},
		"a new Go version": {
			files{goMod: strings.Replace(module, "go 1.27.0", "go 1.28.0", 1)},
			all,
		},
		"a new toolchain": {files{goMod: strings.Replace(module, "go1.27.5", "go1.27.6", 1)}, all},
		"a broken go.mod": {files{goMod: "require (\n"}, all},
	}
}

// bazelCases change MODULE.bazel.
func bazelCases() map[string]selection {
	return map[string]selection{
		"another Bazel module": {
			files{moduleBazel: strings.Replace(statements, "3.5.0", "3.6.0", 1)},
			onlyRoot,
		},
		"a comment on rules_go": {files{moduleBazel: statements + "# rules_go note\n"}, onlyRoot},
		"a new rules_go": {
			files{moduleBazel: strings.Replace(statements, "0.65.0", "0.66.0", 1)},
			all,
		},
		"a new linter": {
			files{moduleBazel: strings.Replace(statements, "2.16.0", "2.17.0", 1)},
			all,
		},
		"another Go SDK": {
			files{
				moduleBazel: strings.Replace(
					statements,
					`from_file(go_mod = "//:go.mod")`,
					`download(version = "1")`,
					1,
				),
			},
			all,
		},
	}
}

// A module file that is new or gone changes every package.
func TestSelectModuleFiles(t *testing.T) {
	t.Parallel()

	removed := newRepo(t, base())
	removed.git("rm", "-q", goMod)

	without := base()
	delete(without, moduleBazel)

	added := newRepo(t, without)
	added.write(files{moduleBazel: statements})

	for name, dir := range map[string]string{"go.mod": removed.dir, "MODULE.bazel": added.dir} {
		got := lintpackages.Select(t.Context(), dir, head, io.Discard)
		if got != all {
			t.Errorf("%s: got %q", name, got)
		}
	}
}
