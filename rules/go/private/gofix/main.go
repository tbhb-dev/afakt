// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command gofix runs the SDK's fix tool over one package, as `go fix -diff`
// does, from export data and facts that Bazel built. It takes a JSON file (see
// config) that the go_fix aspect writes.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/build"
	"go/parser"
	"go/token"
	"go/version"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// config is one package. Every path is relative to the working directory, and
// the maps are those of cmd/go's vet.cfg for the package's direct imports,
// without the standard library's, which the tool finds itself.
type config struct {
	Fix, Goroot, StdlibDir, GOOS, GOARCH string
	// GoMod gives the Go version of the main module's packages. ModulesTxt,
	// if set, gives that of each vendored one.
	GoMod, ModulesTxt       string
	Vendored                bool
	ImportPath, PackagePath string
	// TestFiles is "exclude" or "only" for the two packages of a go_test,
	// which share its sources, and empty for any other.
	TestFiles                    string
	Tags, Srcs                   []string
	ImportMap, PackageFile, Vetx map[string]string
	VetxOnly                     bool
}

// vetConfig is the part of unitchecker.Config that the tool sets.
type vetConfig struct {
	ID, Compiler, Dir, ImportPath       string
	GoFiles                             []string
	ImportMap, PackageFile, PackageVetx map[string]string
	Standard                            map[string]bool
	Module                              module
	GoVersion, VetxOutput               string
	VetxOnly, SucceedOnTypecheckFailure bool
}

type module struct {
	Path, GoVersion string
	Main            bool
}

// The directive that makes a standard library package export facts that go
// fix acts on in its importers.
const inlineDirective = "//go:fix inline"

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "gofix: %v\n", err)
		os.Exit(1)
	}
}

// run analyzes the package of the config file args[0], writes its facts to
// args[1] and, unless the config wants only facts, its diff to args[2].
func run(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return errors.New("usage: gofix CONFIG VETX [REPORT]")
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	var cfg config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("%s: %w", args[0], err)
	}
	goVersion, err := cfg.goVersion()
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "gofix")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	diff, err := cfg.analyze(ctx, tmp, goVersion, args[1])
	if err != nil {
		return err
	}
	if len(args) > 2 {
		return os.WriteFile(args[2], diff, 0o600)
	}
	return nil
}

// goVersion is the language version the package is analyzed as. A dependency
// that nothing names a version for gets one old enough to export no facts that
// need a new language.
func (c *config) goVersion() (string, error) {
	name, prefix := c.GoMod, "go "
	if c.Vendored {
		name = c.ModulesTxt
		if name == "" {
			return "go1.21", nil
		}
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	version := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		if !c.Vendored {
			if v, ok := strings.CutPrefix(line, prefix); ok {
				return "go" + strings.TrimSpace(v), nil
			}
			continue
		}
		// modules.txt: "# module version", "## explicit; go 1.N", packages.
		if strings.HasPrefix(line, "# ") {
			version = ""
		} else if _, v, ok := strings.Cut(line, "; go "); ok && strings.HasPrefix(line, "## ") {
			version = "go" + v
		} else if line == c.ImportPath && version != "" {
			return version, nil
		}
	}
	return "go1.21", nil
}

// sources keeps the Go files that a pure build for the platform compiles, and
// returns their imports.
func (c *config) sources(srcs []string) (files, imports []string, inline bool, err error) {
	bc := build.Default
	bc.GOOS, bc.GOARCH, bc.BuildTags, bc.CgoEnabled = c.GOOS, c.GOARCH, c.Tags, false
	for _, src := range srcs {
		if !strings.HasSuffix(src, ".go") {
			continue
		}
		match, err := bc.MatchFile(filepath.Dir(src), filepath.Base(src))
		if err != nil {
			return nil, nil, false, err
		}
		if !match {
			continue
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return nil, nil, false, err
		}
		f, err := parser.ParseFile(token.NewFileSet(), src, data, parser.ImportsOnly)
		if err != nil {
			return nil, nil, false, err
		}
		if external := strings.HasSuffix(f.Name.Name, "_test"); (external && c.TestFiles == "exclude") ||
			(!external && c.TestFiles == "only") {
			continue
		}
		var paths []string
		for _, spec := range f.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return nil, nil, false, err
			}
			paths = append(paths, path)
		}
		if slices.Contains(paths, "C") {
			continue
		}
		files = append(files, src)
		imports = append(imports, paths...)
		inline = inline || bytes.Contains(data, []byte(inlineDirective))
	}
	slices.Sort(imports)
	return files, slices.Compact(imports), inline, nil
}

// analyze runs the fix tool over the package and returns its diff.
func (c *config) analyze(ctx context.Context, tmp, goVersion, vetx string) ([]byte, error) {
	files, imports, inline, err := c.sources(c.Srcs)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 || c.VetxOnly && c.factless(goVersion, inline) {
		return nil, os.WriteFile(vetx, nil, 0o600)
	}
	vet := vetConfig{
		ID: c.PackagePath, Compiler: "gc", Dir: filepath.Dir(files[0]), ImportPath: c.PackagePath,
		GoFiles: files, ImportMap: c.ImportMap, PackageFile: c.PackageFile, PackageVetx: c.Vetx,
		Standard: map[string]bool{}, Module: module{Path: "module", GoVersion: goVersion, Main: !c.Vendored},
		GoVersion: goVersion, VetxOutput: vetx,
		VetxOnly: c.VetxOnly, SucceedOnTypecheckFailure: c.VetxOnly,
	}
	if err := c.standard(ctx, tmp, imports, &vet); err != nil {
		return nil, err
	}
	diff, err := c.fix(ctx, tmp, &vet)
	if err != nil {
		return nil, err
	}
	// The tool writes no facts when a dependency fails to type-check.
	if _, err := os.Stat(vetx); errors.Is(err, os.ErrNotExist) {
		return diff, os.WriteFile(vetx, nil, 0o600)
	}
	return diff, nil
}

// factless reports whether a dependency can't export a fact, which spares
// type-checking most of them: it has no inline directive, none of its own
// dependencies has facts, and its language is too old for the other one that
// go fix records, which is about functions that new(expr) replaces.
func (c *config) factless(goVersion string, inline bool) bool {
	for _, name := range c.Vetx {
		if info, err := os.Stat(name); err != nil || info.Size() > 0 {
			return false
		}
	}
	return !inline && version.Compare(goVersion, "go1.26") < 0
}

// standard adds the standard library's imports to vet, with the facts of
// those that have inline directives.
func (c *config) standard(ctx context.Context, tmp string, imports []string, vet *vetConfig) error {
	for _, path := range imports {
		// The importer knows unsafe without an archive.
		if path == "unsafe" {
			vet.ImportMap[path] = path
			continue
		}
		if _, ok := vet.ImportMap[path]; ok {
			continue
		}
		pkg := path
		archive := filepath.Join(c.StdlibDir, filepath.FromSlash(pkg)+".a")
		if _, err := os.Stat(archive); err != nil {
			pkg = "vendor/" + path
			archive = filepath.Join(c.StdlibDir, filepath.FromSlash(pkg)+".a")
		}
		vet.ImportMap[path] = pkg
		vet.PackageFile[pkg] = archive
		vet.Standard[pkg] = true
		// Only the package under check calls these functions itself.
		if vet.VetxOnly {
			continue
		}
		vetx, err := c.standardFacts(ctx, tmp, pkg)
		if err != nil {
			return fmt.Errorf("facts of %s: %w", pkg, err)
		}
		if vetx != "" {
			vet.PackageVetx[pkg] = vetx
		}
	}
	return nil
}

// standardFacts writes the facts of a standard library package that has inline
// directives, and returns "" for one without.
func (c *config) standardFacts(ctx context.Context, tmp, pkg string) (string, error) {
	dir := filepath.Join(c.Goroot, "src", filepath.FromSlash(pkg))
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var srcs []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), "_test.go") {
			srcs = append(srcs, filepath.Join(dir, e.Name()))
		}
	}
	std := *c
	std.TestFiles = ""
	files, imports, inline, err := std.sources(srcs)
	if err != nil || !inline {
		return "", err
	}
	vetx := filepath.Join(tmp, strings.ReplaceAll(pkg, "/", "_")+".vetx")
	vet := vetConfig{
		ID: pkg, Compiler: "gc", Dir: dir, ImportPath: pkg, GoFiles: files,
		ImportMap: map[string]string{}, PackageFile: map[string]string{}, PackageVetx: map[string]string{},
		Standard: map[string]bool{}, VetxOutput: vetx, VetxOnly: true,
	}
	if err := c.standard(ctx, tmp, imports, &vet); err != nil {
		return "", err
	}
	if _, err := c.fix(ctx, tmp, &vet); err != nil {
		return "", err
	}
	return vetx, nil
}

// fix runs the fix tool over vet.
func (c *config) fix(ctx context.Context, tmp string, vet *vetConfig) ([]byte, error) {
	data, err := json.Marshal(vet)
	if err != nil {
		return nil, err
	}
	name := filepath.Join(tmp, "vet.cfg")
	if err := os.WriteFile(name, data, 0o600); err != nil {
		return nil, err
	}
	args := []string{name}
	if !vet.VetxOnly {
		args = []string{"-fix", "-diff", name}
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, c.Fix, args...)
	cmd.Env = []string{"GOROOT=" + c.Goroot, "GOOS=" + c.GOOS, "GOARCH=" + c.GOARCH}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s: %w\n%s", c.ImportPath, err, stderr.String())
	}
	return stdout.Bytes(), nil
}
