// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package vulnscan is the vulnscan command. It runs osv-scanner over the lock files
// in the working directory, and trusts only a complete answer.
package vulnscan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	_ "embed" // For left-out.json.
)

const (
	// The exit statuses besides 0, which means that nothing was found.
	findings = 1
	noResult = 2

	// The scanner skips Go's standard library without this setting. Because a file
	// with it is passed, the scanner ignores every osv-scanner.toml in the tree.
	config = "ScanGoModVersion = true\n"

	fileMode = 0o600
)

var (
	errIncomplete = errors.New("the scanner's report is incomplete")
	errMessage    = errors.New("osv-scanner wrote a message")
	errMissing    = errors.New("missing lock file")
)

// leftOut has the lock files that aren't scanned, each with the reason.
//
//go:embed left-out.json
var leftOut []byte

// report is the part of the scanner's report that the command reads.
type report struct {
	Results []struct {
		Source struct {
			Path string `json:"path"`
		} `json:"source"`
		Packages []scanned `json:"packages"`
	} `json:"results"`
}

type scanned struct {
	Package struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"package"`
	// Each group is one vulnerability, with all its names.
	Groups []struct {
		Aliases []string `json:"aliases"`
	} `json:"groups"`
}

// scanner runs osv-scanner, and says if its exit status reports a vulnerability.
type scanner func(ctx context.Context, args []string) (bool, error)

// Main lists the packages and known vulnerabilities of each lock file below the
// working directory. It returns the exit status.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		_, _ = fmt.Fprintln(stderr, "usage: vulnscan")

		return noResult
	}

	return run(ctx, stdout, stderr, start)
}

func run(ctx context.Context, stdout, stderr io.Writer, scan scanner) int {
	status := 0

	text, found, err := list(ctx, scan)
	if err != nil {
		text, status = fmt.Sprintf("NO RESULT: %v\n", err), noResult
	} else if found {
		status = findings
	}

	_, err = io.WriteString(stdout, text)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "vulnscan:", err)

		return noResult
	}

	return status
}

// list scans the lock files. It returns the text about them, and if they have a
// known vulnerability.
func list(ctx context.Context, scan scanner) (string, bool, error) {
	root, files, err := lockFiles()
	if err != nil {
		return "", false, err
	}

	data, reported, err := query(ctx, scan, root, files)
	if err != nil {
		return "", false, err
	}

	text, found, err := summarize(data, root, files)
	if err == nil && reported && !found {
		err = fmt.Errorf("%w: osv-scanner found something that isn't in it", errIncomplete)
	}

	return text, found, err
}

// query returns the scanner's report about files, and what its exit status says.
func query(ctx context.Context, scan scanner, root string, files []string) ([]byte, bool, error) {
	folder, err := os.MkdirTemp("", "vulnscan-")
	if err != nil {
		return nil, false, fmt.Errorf("make a folder: %w", err)
	}

	defer func() { _ = os.RemoveAll(folder) }()

	settings, output := filepath.Join(folder, "config.toml"), filepath.Join(folder, "report.json")

	err = os.WriteFile(settings, []byte(config), fileMode)
	if err != nil {
		return nil, false, fmt.Errorf("write the configuration: %w", err)
	}

	args := []string{
		"scan", "source", "--config", settings, "--no-call-analysis=all", "--all-packages",
		"--verbosity", "error", "--format", "json", "--output-file", output,
	}
	for _, file := range files {
		args = append(args, "--lockfile", filepath.Join(root, file))
	}

	reported, err := scan(ctx, args)
	if err != nil {
		return nil, false, err
	}

	data, err := os.ReadFile(filepath.Clean(output))
	if err != nil {
		return nil, false, fmt.Errorf("read the report: %w", err)
	}

	return data, reported, nil
}

// lockFiles returns the working directory, and every lock file below it that isn't
// left out.
func lockFiles() (string, []string, error) {
	var (
		found   []string
		reasons map[string]string
		roots   = []string{"go.mod", "pnpm-lock.yaml", "uv.lock"}
	)

	walkErr := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() &&
			(slices.Contains(roots, entry.Name()) || entry.Name() == "package-lock.json") {
			found = append(found, filepath.ToSlash(path))
		}

		return err
	})
	root, rootErr := filepath.Abs(".")

	err := errors.Join(walkErr, rootErr, json.Unmarshal(leftOut, &reasons))
	if err != nil {
		return "", nil, fmt.Errorf("find the lock files: %w", err)
	}

	for _, path := range slices.Sorted(maps.Keys(reasons)) {
		if !slices.Contains(found, path) {
			return "", nil, fmt.Errorf("%w: left-out.json names %s", errMissing, path)
		}
	}

	found = slices.DeleteFunc(found, func(path string) bool { return reasons[path] != "" })

	for _, path := range roots {
		if !slices.Contains(found, path) {
			return "", nil, fmt.Errorf("%w: %s", errMissing, path)
		}
	}

	return root, found, nil
}

// start runs the osv-scanner on PATH. Any output means that it skipped something,
// even when it exits with 0 or 1.
func start(ctx context.Context, args []string) (bool, error) {
	//nolint:gosec // No shell reads the paths.
	command := exec.CommandContext(ctx, "osv-scanner", args...)
	command.WaitDelay = time.Second // For output that a child of the scanner keeps open.

	output, err := command.CombinedOutput()
	message := strings.TrimSpace(string(output))

	if ctx.Err() != nil {
		return false, fmt.Errorf("osv-scanner was stopped: %w", ctx.Err())
	}

	exit, ok := errors.AsType[*exec.ExitError](err)
	reported := ok && exit.ExitCode() == findings

	if err != nil && !reported {
		return false, fmt.Errorf("run osv-scanner: %w: %s", err, message)
	}

	if len(output) > 0 {
		return false, fmt.Errorf("%w: %s", errMessage, message)
	}

	return reported, nil
}

var _ error = (*exec.ExitError)(nil)

// summarize describes each of the files below root. It fails if the report has no
// package for one of them.
func summarize(data []byte, root string, files []string) (string, bool, error) {
	var all report

	err := json.Unmarshal(data, &all)
	if err != nil {
		return "", false, fmt.Errorf("parse the report: %w", err)
	}

	packages := make(map[string][]scanned)
	for _, result := range all.Results {
		packages[result.Source.Path] = append(packages[result.Source.Path], result.Packages...)
	}

	var text strings.Builder

	found := false

	for _, file := range files {
		inFile := packages[filepath.Join(root, file)]
		if len(inFile) == 0 {
			return "", false, fmt.Errorf("%w: no packages for %s", errIncomplete, file)
		}

		fmt.Fprintf(&text, "%s: %d packages\n", file, len(inFile))

		for _, entry := range inFile {
			for _, group := range entry.Groups {
				found = true

				fmt.Fprintf(&text, "  VULNERABLE: %s %s: %s\n",
					entry.Package.Name, entry.Package.Version, strings.Join(group.Aliases, ", "))
			}
		}
	}

	return text.String(), found, nil
}
