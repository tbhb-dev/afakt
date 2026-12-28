// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package folderstest has the test that the folders drivers of all systems share.
package folderstest

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/folders"
)

// Matrix compares every folder and error that driver gives with the lines in want.
// It takes each mix of a home, a folder for the assets from a config file, and one
// from the environment: none, a relative one, and one below root. The keys of names
// are paths that differ between hosts, and want has their values instead. It shows
// the working directory as $WORKDIR.
func Matrix(
	t *testing.T, driver folders.Resolver, want, root string, names map[string]string,
) {
	t.Helper()

	workdir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	shown := map[string]string{workdir: "$WORKDIR"}
	maps.Copy(shown, names)

	var got strings.Builder

	for _, local := range []bool{false, true} {
		for _, home := range []string{"", "home", root + "home"} {
			for _, file := range []string{"", "file", root + "file"} {
				for _, env := range []string{"", "env", root + "env"} {
					assets := folders.Assets{File: file, Env: env}
					fmt.Fprintf(&got, "local=%t home=%q file=%q env=%q: %s\n",
						local, home, file, env, answer(t, driver, home, assets, local))
				}
			}
		}
	}

	text := got.String()

	// The longest path first, because one of them can contain another.
	paths := slices.SortedFunc(maps.Keys(shown), func(a, b string) int {
		return cmp.Compare(len(b), len(a))
	})
	for _, path := range paths {
		text = strings.ReplaceAll(text, path, shown[path])
	}

	if text != want {
		t.Errorf("the folders differ from the list:\n%s", text)
	}
}

func answer(
	t *testing.T, driver folders.Resolver, home string, assets folders.Assets, local bool,
) string {
	t.Helper()

	vars := map[string]string{"HOME": home}
	lookup := func(name string) (string, bool) { return vars[name], vars[name] != "" }

	var (
		found folders.Folders
		err   error
	)

	if local {
		found, err = driver.Local(t.Context(), lookup, assets)
	} else {
		found, err = driver.Resolve(lookup, assets, false)
	}

	return fmt.Sprintf("%+v, %v", found, err)
}
