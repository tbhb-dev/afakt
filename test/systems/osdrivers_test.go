// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package systems_test

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The lists for RFC 0018's tree.
var (
	// Below an osdrivers folder, a file's path says which systems build it.
	osdrivers = regexp.MustCompile(`(^|/)osdrivers(/|$)`)

	// The folders of RFC 0018's tree.
	modular = regexp.MustCompile(
		`^(internal/(modules|platform|httpapi|guestclient)|pdk|sdk|cmd/[^/]+-next)(/|$)`,
	)
)

// checkFiles applies the rules that look at one file at a time.
func checkFiles(found map[string][]string, packages map[string][]source, folder string,
	files []source,
) {
	job := isJob(packages, folder)
	named := osdrivers.MatchString(folder) && !exempt.MatchString(folder)

	for _, file := range files {
		if !job {
			checkFile(found, folder, file)
		}

		checkImports(found, packages, file)

		if named {
			checkPath(found, folder, file)
		}
	}
}

// home names where the code for one system goes, in the tree of a folder.
func home(folder string) string {
	if modular.MatchString(folder) {
		return "a folder below one named osdrivers"
	}

	return "internal/driver/{linux,macos,windows}"
}

// mayPick reports whether a picker has something to pick. Below an osdrivers
// folder, that's a folder for one system, beside the picker or in the nearest
// osdrivers.
func mayPick(packages map[string][]source, folder string) bool {
	if slices.Contains(picked, folder) {
		return true
	}

	before, _, inside := strings.CutLast(folder, "osdrivers/")
	if !inside {
		return false
	}

	for other := range packages {
		for _, above := range []string{path.Dir(folder), before + "osdrivers"} {
			rest, below := strings.CutPrefix(other, above+"/")
			first, _, _ := strings.Cut(rest, "/")

			if below && slices.Contains([]string{"linux", "macos", "windows"}, first) {
				return true
			}
		}
	}

	return false
}

// isModuleRoot reports whether folder is the root package of the module that
// contains concern. RFC 0018 lets an osdrivers package import its module root.
func isModuleRoot(concern, folder string) bool {
	if !strings.HasPrefix(concern, "internal/modules/") {
		return false
	}

	root, _, ok := strings.Cut(strings.TrimPrefix(concern, "internal/modules/"), "/")

	return ok && folder == "internal/modules/"+root
}

// isJob reports whether a folder holds one job's code for every system.
func isJob(packages map[string][]source, folder string) bool {
	return job.MatchString(folder) && !trees.MatchString(folder) && !picker.MatchString(folder) &&
		len(packages[folder+"/host"]) == 0
}

// ending returns the last word of a file's name, before _test and _internal.
func ending(name string) string {
	stem := strings.TrimSuffix(strings.TrimSuffix(path.Base(name), ".go"), "_test")
	stem = strings.TrimSuffix(stem, "_internal")

	if at := strings.LastIndex(stem, "_"); at >= 0 {
		return stem[at+1:]
	}

	return ""
}

// forUnix reports whether a file is for Linux and macOS, as its build constraint
// says it.
func forUnix(file source, builds []string) bool {
	return (file.alone || file.withC) && slices.Equal(builds, unixes)
}

// checkPath compares the systems that build a file below an osdrivers folder
// with what its path says.
func checkPath(found map[string][]string, folder string, file source) {
	builds := slices.Concat(file.builds, file.pure)
	slices.Sort(builds)
	builds = slices.Compact(builds)

	switch end := ending(file.name); {
	case len(builds) == 0:
		reportf(found, file.name, "builds on no system: take out its build constraint")
	case end == unixName:
		if !forUnix(file, builds) {
			reportf(found, file.name, "has a name for Linux and macOS, and builds on %v: "+
				"add the line //go:build unix, with no other condition than cgo", builds)
		}
	case slices.Contains(systems, end):
		if !slices.Equal(builds, []string{end}) {
			reportf(found, file.name, "has a name for %s, and builds on %v: make its name and "+
				"its build constraint agree", end, builds)
		}
	case end == "other":
		if everywhere(file) {
			reportf(found, file.name, "has a name for the rest of the systems, and every "+
				"system builds it")
		}
	case !trees.MatchString(folder):
		// A folder for one system says it, and checkDriver holds its files to that.
		checkUnnamed(found, file, builds)
	}
}

// checkUnnamed looks for a file that isn't for all three systems, though its path
// says that it is.
func checkUnnamed(found map[string][]string, file source, builds []string) {
	switch {
	case slices.Equal(builds, unixes):
		reportf(found, file.name, "has code that Linux and macOS share: end its name in _unix.go, "+
			"and add the line //go:build unix")
	case len(builds) < len(systems):
		reportf(found, file.name, "builds on %v, and its path says all three: end its name in "+
			"_linux.go, _darwin.go, _windows.go or _other.go", builds)
	case !everywhere(file):
		reportf(found, file.name, "builds on %v with cgo and on %v without: move the code that "+
			"needs cgo into the file for its system", file.builds, file.pure)
	}
}

// The files and the texts that the test below plants.
const (
	sharedUnix    = "//go:build unix\n\n" + shared
	sharedWindows = "//go:build windows\n\n" + shared
	inModule      = "internal/modules/m/internal/"
	jobFiles      = "internal/platform/osdrivers/files/"
	nested        = inModule + "adapters/a/osdrivers/"
	smallPicker   = "internal/platform/osdrivers/service/host/a.go"
)

// TestOsdriversMistakes plants one file in the new tree, beside a job's package,
// drivers and their picker that are fine.
func TestOsdriversMistakes(t *testing.T) {
	t.Parallel()

	for name, mistake := range osdriversMistakes() {
		planted := map[string]string{
			jobFiles + "a.go":         shared,
			nested + "linux/a.go":     "//go:build linux\n\n" + shared,
			nested + "host/a.go":      shared,
			inModule + "guest/a.go":   shared,
			jobFiles + "a_unix.go":    sharedUnix,
			jobFiles + "a_windows.go": shared,
		}
		if mistake.file != "" {
			planted[mistake.file] = mistake.text
		}

		packages, err := read(plant(planted))
		if err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, problems := range check(packages) {
			got = append(got, problems...)
		}

		if (mistake.want == "") != (len(got) == 0) ||
			!strings.Contains(strings.Join(got, "\n"), mistake.want) {
			t.Errorf("%s: found %q, want %q", name, got, mistake.want)
		}
	}
}

// osdriversMistakes are the files to plant, and what each one's finding says.
func osdriversMistakes() map[string]struct{ file, text, want string } {
	return map[string]struct{ file, text, want string }{
		"nothing else": {"", "", ""},
		"a driver outside osdrivers": {
			inModule + "adapters/a/a_linux.go",
			shared,
			"into a folder below",
		},
		"a driver outside PDK osdrivers": {
			"pdk/go/bytesize/a_linux.go",
			shared,
			"into a folder below",
		},
		"a system without a name": {jobFiles + "b.go", sharedWindows, "path says all three"},
		"a named internal test": {
			jobFiles + "b_windows_internal_test.go",
			sharedWindows,
			"",
		},
		"a name that isn't kept": {
			jobFiles + "b_linux_internal_test.go",
			shared,
			"name for linux",
		},
		"unix without its name": {
			jobFiles + "b.go",
			sharedUnix,
			"end its name in _unix.go",
		},
		"unix and cgo": {
			jobFiles + "b_unix.go",
			"//go:build unix && cgo\n\n" + shared,
			"",
		},
		"unix for one processor": {
			jobFiles + "b_unix.go",
			"//go:build unix && arm64\n\n" + shared,
			"with no other",
		},
		"the rest": {
			jobFiles + "b_other.go",
			"//go:build !linux\n\n" + shared,
			"",
		},
		"the rest of nothing": {jobFiles + "b_other.go", shared, "rest of the systems"},
		"another system's driver": {
			nested + "linux/b.go",
			sharedWindows,
			"in the drivers for linux",
		},
		"a driver with any name": {
			nested + "linux/b/c.go",
			"//go:build linux\n\n" + shared,
			"",
		},
		"a picker for a small job":      {smallPicker, shared, "for a small job"},
		"a driver outside its picker":   {nested + "host/b.go", goos, "into a folder below"},
		"a guest that needs no drivers": {inModule + "guest/b_linux.go", xsys, ""},
		"an import from every system": {
			inModule + "app/a.go",
			"package p\nimport _ \"" + module + nested + "linux\"\n",
			"which is for [linux] only",
		},
	}
}
