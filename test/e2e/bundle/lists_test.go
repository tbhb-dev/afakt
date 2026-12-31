// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package bundle_test

import (
	"os"
	"regexp"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/testutil"
)

// Each list names each program of a release once, so that a change to one list can't
// leave another behind. release_bundle_test checks release.yml against bundle.py.
func TestReleaseListsAgree(t *testing.T) {
	t.Parallel()

	// Each pattern's groups hold the names, one or many in each.
	for name, list := range map[string]struct{ file, pattern string }{
		"bundle.py":            {"BUNDLE_SCRIPT", `(?s)\nPROGRAMS = \((.*?)\)`},
		"build.sh for Linux":   {"BUNDLE_BUILD", `(?s)\n  commands=\((.*?)\)`},
		"build.sh for macOS":   {"BUNDLE_BUILD", `\n  build_targets darwin_arm64 //cmd/(\S+)`},
		"macos-sign.sh":        {"BUNDLE_SIGNING", `\nprograms=\((.*?)\)`},
	} {
		content := read(t, testutil.Runfile(t, os.Getenv(list.file)))
		word := regexp.MustCompile(`afakt[a-z-]*`)

		var got []string
		for _, match := range regexp.MustCompile(list.pattern).FindAllStringSubmatch(string(content), -1) {
			got = append(got, word.FindAllString(match[1], -1)...)
		}

		want := programs()

		slices.Sort(got)
		slices.Sort(want)

		if !slices.Equal(got, want) {
			t.Errorf("%s lists %q, want %q", name, got, want)
		}
	}
}
