// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestMain doubles as govulncheck. With FAKE_GOVULNCHECK set it is a fake
// govulncheck that checks it was run with the arguments and environment the
// runner passes, and answers each of the three runs the real one is given
// from FAKE_SCAN, FAKE_TEXT (the report, after the JSON it read) and
// FAKE_SARIF, exiting with FAKE_SCAN_RC, FAKE_TEXT_RC and FAKE_SARIF_RC.
func TestMain(m *testing.M) {
	if os.Getenv("FAKE_GOVULNCHECK") != "" {
		os.Exit(fakeGovulncheck())
	}

	os.Exit(m.Run())
}

func fakeGovulncheck() int {
	// The working directory isn't checked: on Windows, rules_go's test
	// main changes it before TestMain runs. The smoke module's
	// govulncheck_test runs the real govulncheck in the module.
	if proxy := os.Getenv("GOPROXY"); proxy != "off" {
		fmt.Fprintf(os.Stderr, "fake govulncheck: GOPROXY is %q\n", proxy)

		return 4
	}

	var out, rc string

	args := strings.Join(os.Args[1:], " ")
	if name := os.Getenv("FAKE_CALLS"); name != "" {
		if err := recordCall(name, args); err != nil {
			fmt.Fprintf(os.Stderr, "fake govulncheck: record call: %v\n", err)

			return 4
		}
	}

	switch args {
	case "-format json ./...":
		out, rc = os.Getenv("FAKE_SCAN"), os.Getenv("FAKE_SCAN_RC")
	case "-mode=convert -format text":
		in, _ := io.ReadAll(os.Stdin)
		out, rc = os.Getenv("FAKE_TEXT")+" of "+string(in), os.Getenv("FAKE_TEXT_RC")
	case "-mode=convert -format sarif":
		out, rc = os.Getenv("FAKE_SARIF"), os.Getenv("FAKE_SARIF_RC")
	default:
		fmt.Fprintf(os.Stderr, "fake govulncheck: arguments %q\n", args)

		return 4
	}

	fmt.Print(out)

	if rc != "0" {
		fmt.Fprintln(os.Stderr, "fake govulncheck: failing")
	}

	n, _ := strconv.Atoi(rc)

	return n
}

func recordCall(name, args string) error {
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return fmt.Errorf("open command log: %w", err)
	}

	_, err = fmt.Fprintln(file, args)

	return errors.Join(err, file.Close())
}

// fake makes the binary under test a govulncheck that finds nothing.
func fake(t *testing.T) {
	t.Helper()
	t.Setenv("FAKE_GOVULNCHECK", "1")
	// The runner takes the GO* variables out of the fake's environment, and
	// among them rules_go's GO_TEST_WRAP, which says this binary is already
	// the wrapped test. With XML_OUTPUT_FILE set the fake would wrap itself
	// and print the test log, not its answer. (Setenv first, for its
	// restoring the variable afterwards.)
	t.Setenv("XML_OUTPUT_FILE", "")

	if err := os.Unsetenv("XML_OUTPUT_FILE"); err != nil {
		t.Fatal(err)
	}

	t.Setenv("FAKE_SCAN", `{"scan":1}`)
	t.Setenv("FAKE_SCAN_RC", "0")
	t.Setenv("FAKE_TEXT", "report")
	t.Setenv("FAKE_TEXT_RC", "0")
	t.Setenv(
		"FAKE_SARIF",
		`{"runs":[{"results":[{"locations":[{"physicalLocation":`+
			`{"artifactLocation":{"uri":"go.mod","uriBaseId":"%SRCROOT%"}}}]}]}]}`,
	)
	t.Setenv("FAKE_SARIF_RC", "0")
}

func config(t *testing.T) runConfig {
	t.Helper()
	dir := t.TempDir()

	goMod := filepath.Join(dir, "go.mod")
	if err := os.WriteFile(goMod, []byte("module m\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	manifest := filepath.Join(dir, "manifest")
	if err := os.WriteFile(manifest, []byte("mod\t"+goMod+"\tgo.mod\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	return runConfig{
		govulncheck: self,
		goBin:       filepath.Join("sdk", "bin", "go"),
		manifest:    manifest,
		prefix:      "mod/",
		sarif:       filepath.Join(dir, "out", "govulncheck.sarif"),
	}
}

//nolint:paralleltest // fake changes the environment.
func TestRunRendersOneScanTwice(t *testing.T) {
	fake(t)
	c := config(t)

	var out bytes.Buffer

	found, err := run(t.Context(), c, &out)
	if err != nil || found {
		t.Fatalf("found %v, %v", found, err)
	}

	if got, want := out.String(), `report of {"scan":1}`; got != want {
		t.Errorf("text is %q, want %q", got, want)
	}

	data, err := os.ReadFile(c.sarif)
	if err != nil || !strings.Contains(string(data), `"uri": "mod/go.mod"`) {
		t.Errorf("SARIF is %s, %v", data, err)
	}
}

func TestRunWritesNoSarifUnlessAsked(t *testing.T) {
	fake(t)
	t.Setenv("FAKE_SARIF_RC", "1") // would fail the run if it were asked for
	c := config(t)

	c.sarif = ""
	if found, err := run(t.Context(), c, io.Discard); err != nil || found {
		t.Fatalf("found %v, %v", found, err)
	}
}

func TestRunReportsAVulnerabilityAfterWritingTheSarif(t *testing.T) {
	fake(t)
	t.Setenv("FAKE_TEXT_RC", "3")
	c := config(t)

	var out bytes.Buffer

	found, err := run(t.Context(), c, &out)
	if err != nil || !found {
		t.Fatalf("found %v, %v", found, err)
	}

	if !strings.HasPrefix(out.String(), "report of ") {
		t.Errorf("text is %q", out.String())
	}

	if _, err := os.Stat(c.sarif); err != nil {
		t.Errorf("no SARIF for a failing scan: %v", err)
	}
}

func TestRunRejects(t *testing.T) {
	for name, tc := range map[string]struct {
		env, value, want string
	}{
		"failed scan":       {"FAKE_SCAN_RC", "1", "scan: exit status 1\nfake govulncheck: failing"},
		"failed SARIF":      {"FAKE_SARIF_RC", "1", "convert to SARIF: exit status 1"},
		"unreadable SARIF":  {"FAKE_SARIF", "{", "unreadable SARIF"},
		"failed text":       {"FAKE_TEXT_RC", "1", "convert to text: exit status 1"},
		"other failed text": {"FAKE_TEXT_RC", "4", "convert to text: exit status 4"},
	} {
		t.Run(name, func(t *testing.T) {
			fake(t)
			t.Setenv(tc.env, tc.value)
			c := config(t)

			var stdout bytes.Buffer

			_, err := run(t.Context(), c, &stdout)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err is %v, want it to contain %q", err, tc.want)
			}

			requireNoReports(t, c, &stdout)
		})
	}
}

func TestRunRejectsAMissingManifest(t *testing.T) {
	t.Parallel()

	c := config(t)

	c.manifest = filepath.Join(t.TempDir(), "absent")
	if _, err := run(t.Context(), c, io.Discard); err == nil {
		t.Error("a missing manifest was read")
	}
}

//nolint:paralleltest // fake changes the environment.
func TestRunRejectsASarifThatCannotBeWritten(t *testing.T) {
	fake(t)
	c := config(t)
	// A file where the SARIF's directory should be.
	if err := os.WriteFile(filepath.Join(filepath.Dir(c.manifest), "out"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := run(t.Context(), c, io.Discard); err == nil {
		t.Error("a SARIF was written under a file")
	}

	c.sarif = filepath.Dir(c.manifest) // a directory
	if _, err := run(t.Context(), c, io.Discard); err == nil {
		t.Error("a SARIF was written over a directory")
	}
}

//nolint:paralleltest // fake changes the environment.
func TestRunRejectsUnwritableStdout(t *testing.T) {
	fake(t)

	reader, writer := io.Pipe()
	defer func() { _ = writer.Close() }()

	_ = reader.Close()

	if _, err := run(t.Context(), config(t), writer); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("write to a closed pipe returned %v", err)
	}
}

func TestMoveToRoot(t *testing.T) {
	t.Parallel()

	doc := []any{
		map[string]any{
			"uri":       "a.go",
			"uriBaseId": "%SRCROOT%",
			"x":         map[string]any{"uri": "b.go", "uriBaseId": "%SRCROOT%"},
		},
		map[string]any{"uri": "golang.org/x/text@v0.3.6/p.go", "uriBaseId": "%GOMODCACHE%"},
		map[string]any{"uri": "no-base.go"},
		"text",
	}
	moveToRoot(doc, "mod/")

	want := `[map[uri:mod/a.go uriBaseId:%SRCROOT% x:map[uri:mod/b.go uriBaseId:%SRCROOT%]] ` +
		`map[uri:golang.org/x/text@v0.3.6/p.go uriBaseId:%GOMODCACHE%] map[uri:no-base.go] text]`
	if got := fmt.Sprint(doc); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
}

func runnerArgs(c runConfig) []string {
	return []string{
		"-govulncheck", c.govulncheck, "-go", c.goBin, "-manifest", c.manifest,
		"-prefix", c.prefix, "-sarif", c.sarif,
	}
}

// late reports cancellation only through Err. The embedded context's Done
// channel stays open while the commands run.
type late struct{ context.Context } //nolint:containedctx // It is a context.

func (late) Err() error { return context.Canceled }

//nolint:paralleltest // requireStopped changes the environment.
func TestRunMainStopped(t *testing.T) {
	t.Run("already stopped", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		requireStopped(ctx, t, "", "scan: context canceled")
	})
	t.Run("stopped before publishing", func(t *testing.T) {
		const calls = "-format json ./...\n-mode=convert -format sarif\n-mode=convert -format text\n"
		requireStopped(late{t.Context()}, t, calls, "stopped before the report: context canceled")
	})
}

func requireStopped(ctx context.Context, t *testing.T, calls, diagnostic string) {
	t.Helper()
	fake(t)

	c := config(t)

	record := filepath.Join(t.TempDir(), "calls")
	if err := os.WriteFile(record, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("FAKE_CALLS", record)

	tmp := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, tmp)
	}

	var stdout, stderr bytes.Buffer
	if rc := runMain(ctx, runnerArgs(c), &stdout, &stderr); rc != 1 {
		t.Errorf("exit %d, want 1", rc)
	}

	if !strings.Contains(stderr.String(), diagnostic) {
		t.Errorf("stderr is %q, want it to contain %q", &stderr, diagnostic)
	}

	requireNoReports(t, c, &stdout)

	if got, err := os.ReadFile(record); err != nil || string(got) != calls {
		t.Errorf("commands run: %q, %v, want %q", got, err, calls)
	}

	if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
		t.Errorf("scratch directory entries: %v, %v, want none", left, err)
	}
}

func requireNoReports(t *testing.T, c runConfig, stdout *bytes.Buffer) {
	t.Helper()

	if stdout.Len() != 0 {
		t.Errorf("printed a report: %s", stdout)
	}

	if _, err := os.Stat(filepath.Dir(c.sarif)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("SARIF directory was published: %v", err)
	}
}

// The scan's output and both conversions are good here, so only its exit
// status keeps it from counting as "nothing found".
func TestRunMainRejectsAFailedScan(t *testing.T) {
	fake(t)
	t.Setenv("FAKE_SCAN_RC", "1")
	c := config(t)

	var stdout, stderr bytes.Buffer

	rc := runMain(t.Context(), runnerArgs(c), &stdout, &stderr)
	if rc != 1 || !strings.Contains(stderr.String(), "govulncheck: scan:") {
		t.Errorf("a failed scan exits %d: %s", rc, &stderr)
	}

	requireNoReports(t, c, &stdout)
}

func TestRunMain(t *testing.T) {
	fake(t)
	c := config(t)
	args := runnerArgs(c)

	var stdout, stderr bytes.Buffer
	if rc := runMain(t.Context(), args, &stdout, &stderr); rc != 0 {
		t.Fatalf("exit %d\n%s", rc, &stderr)
	}

	if stdout.Len() == 0 {
		t.Error("the report was not printed")
	}

	t.Setenv("FAKE_TEXT_RC", "3")
	stderr.Reset()

	rc := runMain(t.Context(), args, io.Discard, &stderr)
	if rc != 1 || !strings.Contains(stderr.String(), "FAIL: the code calls vulnerable functions") {
		t.Errorf("a vulnerability exits %d: %s", rc, &stderr)
	}

	if rc := runMain(t.Context(), args[:4], io.Discard, io.Discard); rc != 2 {
		t.Errorf("missing flags exit %d, want 2", rc)
	}

	if rc := runMain(t.Context(), []string{"-nope"}, io.Discard, io.Discard); rc != 2 {
		t.Errorf("a bad flag exits %d, want 2", rc)
	}
}
