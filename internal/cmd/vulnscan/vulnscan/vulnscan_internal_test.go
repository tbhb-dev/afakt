// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vulnscan

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// clean is the output for the files of inTree. No list names the one in new/.
const clean = "go.mod: 2 packages\nnew/package-lock.json: 2 packages\n" +
	"pnpm-lock.yaml: 2 packages\nuv.lock: 2 packages\n"

// inTree moves to a folder with lock files, and puts the fake scanner on PATH. The
// fault is the name of a file that's missing, or one that the fake knows. A test that
// calls it can't run in parallel.
func inTree(t *testing.T, fault string) {
	t.Helper()

	_, err := exec.LookPath("/bin/sh")
	if err != nil {
		t.Skip("the fake scanner is a shell script:", err) // On Windows.
	}

	fake, pathErr := filepath.Abs("testdata")

	var reasons map[string]string

	err = errors.Join(pathErr, json.Unmarshal(leftOut, &reasons))

	t.Setenv("PATH", fake+string(filepath.ListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAULT", fault)
	t.Chdir(t.TempDir())

	files := []string{"go.mod", "new/package-lock.json", "pnpm-lock.yaml", "uv.lock"}
	for _, file := range slices.AppendSeq(files, maps.Keys(reasons)) {
		err = errors.Join(err, os.MkdirAll(filepath.Dir(file), 0o700),
			os.WriteFile(file, nil, fileMode))
	}

	_ = os.Remove(fault) // Most faults aren't files.

	if err != nil {
		t.Fatal(err)
	}
}

func check(ctx context.Context, t *testing.T, status int, want string) {
	t.Helper()

	var stdout, stderr strings.Builder

	got := Main(ctx, nil, &stdout, &stderr)
	if got != status || stdout.String() != want || stderr.String() != "" {
		t.Errorf("got status %d, %q, and\n%s\nwant status %d and\n%s",
			got, &stderr, &stdout, status, want)
	}
}

//nolint:paralleltest // Each case has its own working directory and PATH.
func TestScan(t *testing.T) {
	const (
		incomplete = "NO RESULT: the scanner's report is incomplete: "
		missing    = "NO RESULT: missing lock file: "
		fixture    = "rules/go/tests/fmt/clean/go.mod"
	)

	for fault, test := range map[string]struct {
		status int
		want   string
	}{
		"": {0, clean},
		"finding": {1, strings.Replace(clean, "uv.lock",
			"  VULNERABLE: domutils 3.2.2: CVE-2026-145165, GHSA-42h4-gpjh-8xhf\nuv.lock", 1)},
		"message":         {2, "NO RESULT: osv-scanner wrote a message: a source failed\n"},
		"message-finding": {2, "NO RESULT: osv-scanner wrote a message: a source failed\n"},
		"127":             {2, "NO RESULT: run osv-scanner: exit status 127: a source failed\n"},
		"128":             {2, "NO RESULT: run osv-scanner: exit status 128: a source failed\n"},
		"missing":         {2, incomplete + "no packages for uv.lock\n"},
		"empty":           {2, incomplete + "no packages for uv.lock\n"},
		"unlisted":        {2, incomplete + "osv-scanner found something that isn't in it\n"},
		"broken":          {2, "NO RESULT: parse the report: unexpected end of JSON input\n"},
		"go.mod":          {2, missing + "go.mod\n"},
		"pnpm-lock.yaml":  {2, missing + "pnpm-lock.yaml\n"},
		"uv.lock":         {2, missing + "uv.lock\n"},
		fixture:           {2, missing + "left-out.json names " + fixture + "\n"},
	} {
		t.Run(fault, func(t *testing.T) {
			inTree(t, fault)
			check(t.Context(), t, test.status, test.want)
		})
	}
}

func TestNoScanner(t *testing.T) {
	inTree(t, "")
	t.Setenv("PATH", t.TempDir())
	check(t.Context(), t, noResult,
		"NO RESULT: run osv-scanner: exec: \"osv-scanner\": executable file not found in $PATH: \n")
}

// Only a real child shows that cancellation ends it. The fake opens the pipe once it
// runs, and would then sleep for longer than this test may take.
//
//nolint:paralleltest // It changes the working directory and PATH.
func TestCancel(t *testing.T) {
	inTree(t, "hang")

	err := exec.CommandContext(t.Context(), "mkfifo", "started").Run()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())

	go func() {
		_, _ = os.ReadFile("started")

		cancel()
	}()

	check(ctx, t, noResult, "NO RESULT: osv-scanner was stopped: context canceled\n")
}

//nolint:paralleltest // It changes the working directory and PATH.
func TestUnusable(t *testing.T) {
	inTree(t, "")

	var stdout, stderr strings.Builder

	status := Main(t.Context(), []string{"extra"}, &stdout, &stderr)
	if status != noResult || stdout.String() != "" || stderr.String() != "usage: vulnscan\n" {
		t.Errorf("an argument: got status %d, %q and %q", status, &stdout, &stderr)
	}

	silent := func(context.Context, []string) (bool, error) { return false, nil }

	status = run(t.Context(), &stdout, &stderr, silent)
	if status != noResult || !strings.HasPrefix(stdout.String(), "NO RESULT: read the report: ") {
		t.Errorf("no report: got status %d and %q", status, &stdout)
	}

	reader, closed := io.Pipe()
	_ = reader.Close()

	status = Main(t.Context(), nil, closed, &stderr)
	if status != noResult || !strings.HasSuffix(stderr.String(), "write on closed pipe\n") {
		t.Errorf("closed output: got status %d and %q", status, &stderr)
	}
}

// FuzzReport checks a safety property: whatever summarize accepts has packages for
// each file, and it never keeps quiet about a finding.
func FuzzReport(f *testing.F) {
	counts := regexp.MustCompile(`\Aa: [1-9]\d* packages\nb: [1-9]\d* packages\n\z`)

	f.Fuzz(func(t *testing.T, data []byte) {
		text, found, err := summarize(data, "/tree", []string{"a", "b"})
		if err != nil {
			return
		}

		if !json.Valid(data) || found == counts.MatchString(text) ||
			found != strings.Contains(text, "\n  VULNERABLE: ") {
			t.Errorf("found %v in %q:\n%s", found, data, text)
		}
	})
}
