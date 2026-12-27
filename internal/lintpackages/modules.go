// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package lintpackages

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
)

const (
	goMod       = "go.mod"
	moduleBazel = "MODULE.bazel"
)

// goTools finds a statement in MODULE.bazel about the Go SDK, rules_go or a Go linter.
var goTools = regexp.MustCompile(`\b(go_sdk|rules_go|afakt_rules_go|afakt_rules_golangci_lint\w*|` +
	`afakt_rules_go_arch_lint\w*|golangci[-_]lint|go[-_]arch[-_]lint)\b`)

// dependents lists the Go files that import a changed package or module. It fails if
// the change affects every package.
func dependents(ctx context.Context, top, base string, files []string) ([]string, error) {
	if slices.Contains(files, moduleBazel) {
		err := checkModuleBazel(ctx, top, base)
		if err != nil {
			return nil, err
		}
	}

	imports, err := changedPackages(top, files)
	if err != nil {
		return nil, err
	}

	if slices.Contains(files, goMod) {
		modules, err := changedModules(ctx, top, base)
		if err != nil {
			return nil, err
		}

		imports = append(imports, modules...)
	}

	return importers(ctx, top, imports)
}

// changedPackages returns a pattern for the import of each package with a changed Go
// file. A linter also looks at a type where another package uses it. Nothing imports
// a test.
func changedPackages(top string, files []string) ([]string, error) {
	//nolint:gosec // The name comes from this package.
	content, err := os.ReadFile(filepath.Join(top, goMod))
	if err != nil {
		return nil, fmt.Errorf("read the module's name: %w", err)
	}

	var found []string

	for _, file := range files {
		if strings.HasSuffix(file, ".go") && !strings.HasSuffix(file, "_test.go") {
			name := path.Join(modfile.ModulePath(content), path.Dir(file))
			found = append(found, regexp.QuoteMeta(name)+`"`)
		}
	}

	slices.Sort(found)

	return slices.Compact(found), nil
}

// changedModules returns a pattern for the import of each module whose entry in
// go.mod changed.
func changedModules(ctx context.Context, top, base string) ([]string, error) {
	before, after, err := versions(ctx, top, base, goMod)
	if err != nil {
		return nil, err
	}

	old, err := requirements(before)
	if err != nil {
		return nil, err
	}

	current, err := requirements(after)
	if err != nil {
		return nil, err
	}

	if !slices.Equal(old[""], current[""]) {
		return nil, fmt.Errorf("%w: the Go version", errChanged)
	}

	var found []string

	for _, module := range slices.Sorted(maps.Keys(union(old, current))) {
		if !slices.Equal(old[module], current[module]) {
			found = append(found, regexp.QuoteMeta(module)+`(/|")`)
		}
	}

	return found, nil
}

// importers lists the Go files with an import that matches one of the patterns.
func importers(ctx context.Context, top string, imports []string) ([]string, error) {
	if len(imports) == 0 {
		return nil, nil
	}

	args := []string{"-lzE", "--no-color"}
	for _, name := range imports {
		args = append(
			args,
			"-e",
			`^[[:space:]]*(import[[:space:]]+)?([[:alnum:]_.]+[[:space:]]+)?"`+name,
		)
	}

	out, err := git(ctx, top, "grep", append(args, "--", "*.go", ":!vendor", ":!rules")...)

	// Status 1 means that no file imports one.
	var status *exec.ExitError
	if errors.As(err, &status) && status.ExitCode() == 1 {
		return nil, nil
	}

	return split(out), err
}

// requirements lists what go.mod says about each module. The empty name has the
// Go version. An indirect module that becomes a direct one stays the same.
func requirements(content string) (map[string][]string, error) {
	file, err := modfile.Parse(goMod, []byte(content), nil)
	if err != nil {
		return nil, fmt.Errorf("read go.mod: %w", err)
	}

	found := map[string][]string{}

	if file.Go != nil {
		found[""] = append(found[""], file.Go.Version)
	}

	if file.Toolchain != nil {
		found[""] = append(found[""], file.Toolchain.Name)
	}

	for _, entry := range file.Require {
		found[entry.Mod.Path] = append(found[entry.Mod.Path], entry.Mod.Version)
	}

	for _, entry := range file.Replace {
		found[entry.Old.Path] = append(
			found[entry.Old.Path],
			entry.Old.String()+" => "+entry.New.String(),
		)
	}

	for _, entry := range file.Exclude {
		found[entry.Mod.Path] = append(found[entry.Mod.Path], "not "+entry.Mod.Version)
	}

	for _, entries := range found {
		slices.Sort(entries)
	}

	return found, nil
}

func union(one, other map[string][]string) map[string][]string {
	all := maps.Clone(one)
	maps.Copy(all, other)

	return all
}

// checkModuleBazel fails if a statement about the Go SDK or a Go linter changed.
func checkModuleBazel(ctx context.Context, top, base string) error {
	before, after, err := versions(ctx, top, base, moduleBazel)
	if err != nil {
		return err
	}

	if !slices.Equal(goStatements(before), goStatements(after)) {
		return fmt.Errorf("%w: the Go SDK or a linter in MODULE.bazel", errChanged)
	}

	return nil
}

// goStatements returns the statements of a MODULE.bazel that name a Go tool. The
// format test keeps each statement's start, and nothing else but its closing
// bracket and comments, at the left edge. A text in triple quotes is the exception.
func goStatements(content string) []string {
	var (
		found     []string
		statement strings.Builder
		quoted    bool
	)

	flush := func() {
		if goTools.MatchString(statement.String()) {
			found = append(found, statement.String())
		}

		statement.Reset()
	}

	for line := range strings.Lines(content) {
		if !quoted && strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}

		if !quoted && strings.TrimLeft(line, " \t\r\n)]}") == line {
			flush()
		}

		statement.WriteString(strings.TrimSpace(line) + "\n")

		quoted = quoted != (strings.Count(line, `"""`)%2 == 1)
	}

	flush()
	slices.Sort(found)

	return found
}

// versions returns a file of the root at the base and in the working tree.
func versions(ctx context.Context, top, base, name string) (string, string, error) {
	before, err := git(ctx, top, "show", base+":"+name)
	if err != nil {
		return "", "", err
	}

	//nolint:gosec // The two names come from this package.
	after, err := os.ReadFile(filepath.Join(top, name))
	if err != nil {
		return "", "", fmt.Errorf("read the change: %w", err)
	}

	return before, strings.TrimSuffix(string(after), "\n"), nil
}
