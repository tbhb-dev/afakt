// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

// Later files win, so the order decides which setting counts. A relative folder
// would let the working directory supply settings.
func TestHostConfigFiles(t *testing.T) {
	t.Parallel()

	if (folders.Resolver{}).AllowRelativeAssets() {
		t.Error("allows a relative folder for the assets")
	}

	rapid.Check(t, func(trial *rapid.T) {
		var want []string

		family := rapid.SampledFrom([]string{"afakt", "afakt-next"}).Draw(trial, "family")
		file := "/" + family + "/config.toml"
		entries := rapid.SliceOfN(rapid.Bool(), 0, 5).Draw(trial, "absolute")
		dirs := make([]string, 0, len(entries))

		for index, absolute := range entries {
			dir := strconv.Itoa(index)
			if absolute {
				dir = "/" + dir
				want = append([]string{dir + file}, want...)
			}

			dirs = append(dirs, dir)
		}

		if want == nil {
			want = []string{"/etc/xdg" + file}
		}

		folder := rapid.SampledFrom([]string{"", "relative", "/absolute"})
		home, user := folder.Draw(trial, homeEnv), folder.Draw(trial, "XDG_CONFIG_HOME")

		switch "/absolute" {
		case user:
			want = append(want, "/absolute"+file)
		case home:
			want = append(want, "/absolute/.config"+file)
		}

		env := map[string]string{
			homeEnv: home, "XDG_CONFIG_HOME": user, "XDG_CONFIG_DIRS": strings.Join(dirs, ":"),
		}

		got, err := folders.Resolver{}.HostConfigFiles(func(name string) (string, bool) {
			value, ok := env[name]

			return value, ok
		}, family)
		if err != nil || !slices.Equal(got, want) {
			trial.Fatalf("%v: got %q, %v, want %q", env, got, err, want)
		}
	})
}
