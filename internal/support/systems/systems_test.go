// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package systems_test keeps the code for one operating system in its place: a
// package of its own, or a file beside the same function for the others.
//
//nolint:gochecknoglobals // The lists that a change to the layout edits.
package systems_test

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// linux has its own name because several packages are for it.
const linux = "linux"

// packages run on one system only. Each of their files says so.
var packages = map[string]string{
	"internal/adapter/outbound/cloudhypervisor":               linux,
	"internal/adapter/outbound/vmsandbox":                     linux,
	"internal/adapter/outbound/vmsandbox/hostile":             linux,
	"internal/adapter/outbound/vmsandbox/testdata/guestprobe": linux,
}

// seams hold one function for each system. Say what differs.
var seams = map[string]string{
	"internal/bootstrap/workload": "the driver and the commands of this build",
	"internal/config":             "where the folders are",
	"internal/support/files":      "file locks",
	"internal/support/process":    "start, identity and end of a process",
}

// The steps that end the exceptions, and the reasons of those that stay.
const (
	supervisor = "until every system shares the supervisor and the Mac's part leaves vmprovider"
	framework  = "until the calls to Apple's Virtualization framework have a package for macOS"
	copies     = "until the package cow copies disks, in tbhb-dev/afakt#705"
	fetch      = "until images are fetched on Windows too"
	commands   = "until the commands of a local workload are the same code on every system"
	worker     = "until the worker runs workloads on Linux and Windows"
	sigterm    = "stays: it names syscall.SIGTERM, which every system has"
	proc       = "stays: its test of a folder that another user owns needs Linux's /proc"
)

// exceptions are files that break a rule, and when each one stops. A file that
// no longer breaks one has to leave the list.
var exceptions = map[string]string{
	"cmd/afakt/main.go":                                                  sigterm,
	"internal/adapter/outbound/vmimage/cache.go":                         fetch,
	"internal/adapter/outbound/vmimage/cache_test.go":                    fetch,
	"internal/adapter/outbound/vmimage/clone_darwin.go":                  copies,
	"internal/adapter/outbound/vmimage/clone_linux.go":                   copies,
	"internal/adapter/outbound/vmimage/failure.go":                       fetch,
	"internal/adapter/outbound/vmimage/failure_test.go":                  fetch,
	"internal/adapter/outbound/vmimage/fetch.go":                         fetch,
	"internal/adapter/outbound/vmimage/fetch_test.go":                    fetch,
	"internal/adapter/outbound/vmimage/progress.go":                      fetch,
	"internal/adapter/outbound/vmprovider/adopt_darwin_test.go":          supervisor,
	"internal/adapter/outbound/vmprovider/discover_darwin.go":            supervisor,
	"internal/adapter/outbound/vmprovider/disks_darwin.go":               supervisor,
	"internal/adapter/outbound/vmprovider/disks_darwin_test.go":          supervisor,
	"internal/adapter/outbound/vmprovider/guest_darwin.go":               supervisor,
	"internal/adapter/outbound/vmprovider/images.go":                     supervisor,
	"internal/adapter/outbound/vmprovider/images_darwin_test.go":         supervisor,
	"internal/adapter/outbound/vmprovider/images_test.go":                supervisor,
	"internal/adapter/outbound/vmprovider/launch_darwin.go":              supervisor,
	"internal/adapter/outbound/vmprovider/list_darwin.go":                supervisor,
	"internal/adapter/outbound/vmprovider/list_darwin_test.go":           supervisor,
	"internal/adapter/outbound/vmprovider/lost_darwin.go":                supervisor,
	"internal/adapter/outbound/vmprovider/lost_darwin_test.go":           supervisor,
	"internal/adapter/outbound/vmprovider/main_darwin.go":                supervisor,
	"internal/adapter/outbound/vmprovider/main_darwin_test.go":           supervisor,
	"internal/adapter/outbound/vmprovider/owner_darwin_test.go":          supervisor,
	"internal/adapter/outbound/vmprovider/prepare_darwin.go":             framework,
	"internal/adapter/outbound/vmprovider/provider_darwin.go":            supervisor,
	"internal/adapter/outbound/vmprovider/provider_darwin_test.go":       supervisor,
	"internal/adapter/outbound/vmprovider/provider_local_darwin_test.go": supervisor,
	"internal/adapter/outbound/vmprovider/refusal_darwin_test.go":        supervisor,
	"internal/adapter/outbound/vmprovider/stop_darwin.go":                supervisor,
	"internal/adapter/outbound/vmprovider/stop_darwin_test.go":           supervisor,
	"internal/adapter/outbound/vmprovider/unsupported.go":                framework,
	"internal/adapter/outbound/vmprovider/vz_darwin.go":                  framework,
	"internal/adapter/outbound/vmprovider/vz_darwin_test.go":             framework,
	"internal/bootstrap/localworkload/exec.go":                           sigterm,
	"internal/bootstrap/localworkload/local_darwin.go":                   commands,
	"internal/bootstrap/localworkload/local_darwin_test.go":              commands,
	"internal/bootstrap/localworkload/local_other.go":                    commands,
	"internal/bootstrap/localworkload/local_other_test.go":               commands,
	"internal/bootstrap/localworkload/shell_darwin.go":                   commands,
	"internal/bootstrap/localworkload/shell_darwin_test.go":              commands,
	"internal/bootstrap/server/store_internal_test.go":                   proc,
	"internal/bootstrap/server/workload_darwin.go":                       worker,
	"internal/bootstrap/server/workload_other.go":                        worker,
	"internal/bootstrap/worker/vz_darwin_test.go":                        worker,
}

// skipped folders hold programs that never run beside a local workload.
var skipped = regexp.MustCompile(
	`^(vendor|third_party|rules|images|docs|design|internal/guest|cmd/afakt-guest-init)(/|$)|^\..`,
)

// variant is the part of a file's name that tells the systems apart.
var variant = regexp.MustCompile(`(_(darwin|linux|windows|unix|other|none))?(_test)?\.go$`)

var systems = []string{"darwin/arm64", "linux/amd64", "windows/amd64"}

type repository struct {
	fs.FS

	broken    map[string][]string        // What each file breaks.
	functions map[string]map[string]bool // The systems that each group of files covers.
}

func TestFilesOfOneSystem(t *testing.T) {
	t.Parallel()

	folder := os.Getenv("AFAKT_REPOSITORY")
	if folder == "" {
		folder = "../../.."
	}

	repo := repository{os.DirFS(folder), map[string][]string{}, map[string]map[string]bool{}}

	err := fs.WalkDir(repo, ".", repo.visit)
	if err != nil {
		t.Fatal(err)
	}

	// A walk that found no code would pass without reading anything.
	if len(repo.functions) == 0 {
		t.Fatalf("no code for one system under %s: set AFAKT_REPOSITORY to the repository", folder)
	}

	for function, covered := range repo.functions {
		if len(covered) != len(systems) {
			t.Errorf("%s_*.go builds on %v only: "+
				"add a file with this function for each other system",
				function, slices.Sorted(maps.Keys(covered)))
		}
	}

	for name, problems := range repo.broken {
		if exceptions[name] == "" {
			t.Errorf("%s %s", name, strings.Join(problems, ", and "))
		}
	}

	for name := range exceptions {
		if repo.broken[name] == nil {
			t.Errorf("%s breaks no rule: take it off the list of exceptions", name)
		}
	}
}

//nolint:cyclop // One rule for each case.
func (r repository) visit(name string, entry fs.DirEntry, err error) error {
	if err != nil {
		return err
	}

	if entry.IsDir() && name != "." && skipped.MatchString(name) {
		return fs.SkipDir
	}

	if entry.IsDir() || path.Ext(name) != ".go" {
		return nil
	}

	builds, err := r.builds(name)
	if err != nil {
		return err
	}

	only, seam := packages[path.Dir(name)], seams[path.Dir(name)]

	switch {
	case only != "":
		if !slices.Equal(builds, []string{only}) {
			r.breaksf(name, "builds on %v, but its package is for %s: start the file with "+
				"//go:build %s, or move it to another package", builds, only, only)
		}
	case len(builds) == len(systems):
		return r.checkShared(name)
	case seam == "":
		r.breaksf(name, "builds on %v only: move that code to a package for one system and "+
			"add it to packages, or write the function for each system in a package in seams", builds)
	case !strings.HasSuffix(name, "_test.go"):
		r.cover(variant.ReplaceAllString(name, ""), builds)
	}

	return nil
}

func (r repository) breaksf(name, format string, values ...any) {
	problem := fmt.Sprintf(format, values...)
	if !slices.Contains(r.broken[name], problem) {
		r.broken[name] = append(r.broken[name], problem)
	}
}

func (r repository) cover(function string, builds []string) {
	if r.functions[function] == nil {
		r.functions[function] = map[string]bool{}
	}

	for _, system := range builds {
		r.functions[function][system] = true
	}
}

// builds lists the systems whose compiler reads the file.
func (r repository) builds(name string) ([]string, error) {
	var found []string

	for _, system := range systems {
		target := build.Default
		target.GOOS, target.GOARCH, _ = strings.Cut(system, "/")
		target.CgoEnabled = true
		target.JoinPath = path.Join
		target.OpenFile = func(name string) (io.ReadCloser, error) { return r.Open(name) }

		match, err := target.MatchFile(path.Dir(name), path.Base(name))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		if match {
			found = append(found, target.GOOS)
		}
	}

	return found, nil
}

// checkShared looks for one system's code in a file that every system builds.
func (r repository) checkShared(name string) error {
	if strings.HasSuffix(name, "_test.go") {
		return nil
	}

	data, err := fs.ReadFile(r, name)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	file, err := parser.ParseFile(token.NewFileSet(), name, data, parser.SkipObjectResolution)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	const instead = ": call a function that each system has, from a package in seams, " +
		"or move the code to a package for one system"

	for _, imported := range file.Imports {
		what := strings.Trim(imported.Path.Value, `"`)
		if what == "syscall" || strings.HasPrefix(what, "golang.org/x/sys/") {
			r.breaksf(name, "is shared, but imports %s%s", what, instead)
		}
	}

	ast.Inspect(file, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if ok && selector.Sel.Name == "GOOS" {
			r.breaksf(name, "is shared, but asks for the GOOS%s", instead)
		}

		return true
	})

	return nil
}
