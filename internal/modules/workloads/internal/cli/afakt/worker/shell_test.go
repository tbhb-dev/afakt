// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// asProgram makes the test's program run the worker commands, for a shell to start it.
const asProgram = "AFAKT_TEST_WORKER_PROGRAM"

func TestMain(m *testing.M) {
	if os.Getenv(asProgram) == "" {
		os.Exit(m.Run())
	}

	process := cli.Current("dev")
	err := command(process, trusted, nil).Execute()
	os.Exit(cli.Exit(err, process.Stderr, cli.OutputMode{Format: "", Agent: false}))
}

// installed returns the paths of the shells that this computer has among names. It leaves
// out the bash that Windows has in its own folder, which only starts a Linux that CI lacks.
func installed(names ...string) []string {
	var found []string

	system := strings.ToLower(os.Getenv("SYSTEMROOT"))

	for _, name := range names {
		path, err := exec.LookPath(name)
		launcher := system != "" && strings.HasPrefix(strings.ToLower(path), system) &&
			strings.EqualFold(filepath.Base(path), "bash.exe")

		if err == nil && !launcher {
			found = append(found, path)
		}
	}

	return found
}

// printedJoin runs worker token create against a stand-in server and returns the printed
// command line as a person copies it.
func printedJoin(t *testing.T, text string) string {
	t.Helper()

	body := `{"id":"01981f0e-0000-7000-8000-000000000001","createdAt":"2027-01-01T12:00:00Z",` +
		`"expiresAt":"2027-01-01T12:05:00Z","token":"` + text + `"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)

	var out, stderr strings.Builder

	process := cli.Process{
		Args:   []string{noun, "token", "create", asPlain},
		Stdin:  strings.NewReader(""),
		Stdout: &out, Stderr: &stderr, Version: release,
		LookupEnv: func(string) (string, bool) { return "", false },
	}
	root := new(cobra.Command)
	root.Use, root.SilenceErrors, root.SilenceUsage = "afakt", true, true
	root.SetArgs(process.Args)
	root.SetOut(process.Stdout)
	root.SetErr(process.Stderr)
	output := cli.RegisterOutputFlags(root, "AFAKT_TEST_")
	root.AddCommand(worker.NewCmdWorker(worker.Options{
		Client: func() (*sdk.Client, error) {
			var cfg sdk.Config

			cfg.Address = server.URL

			return sdk.New(cfg)
		},
		Process: process, Output: output, Worker: nil, FolderVariable: "", Terminal: nil,
		ServerFlags: func() string { return "" },
	}))

	err := root.ExecuteContext(t.Context())
	if err != nil {
		t.Fatalf("token create: %v, stderr %q", err, stderr.String())
	}

	_, line, ok := strings.Cut(out.String(), "\n  ")
	line = strings.TrimSuffix(line, "\n")

	if !ok || !strings.Contains(line, " | afakt ") || !strings.Contains(line, "FOLDER") {
		t.Fatalf("unexpected printed command: %q", out.String())
	}

	return line
}

func posixQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

func powerQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", "''") + "'"
}

// A shell gets the printed command and --token through to the worker, and refuses the
// printed command when FOLDER is left in place.
func TestShells(t *testing.T) {
	t.Parallel()

	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	text := pasted(t)
	printed := printedJoin(t, text)

	// Windows has its own PowerShell, which Bazel's PATH can lack.
	windows := filepath.Join(os.Getenv("SYSTEMROOT"),
		"System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	ran := 0

	for _, family := range []struct {
		shells  []string
		flags   []string
		program string
		quote   func(string) string
	}{
		// Also on Windows, where sh and bash read what a POSIX shell reads.
		{installed("sh"), []string{"-c"}, posixQuote(program), posixQuote},
		{installed("bash"), []string{"--noprofile", "--norc", "-c"}, posixQuote(program), posixQuote},
		{installed("zsh"), []string{"-f", "-c"}, posixQuote(program), posixQuote},
		{
			installed("pwsh", "powershell", windows),
			[]string{"-NoProfile", "-NonInteractive", "-Command"},
			"& " + powerQuote(program),
			powerQuote,
		},
	} {
		pastedLine := strings.Replace(printed, " | afakt ", " | "+family.program+" ", 1)

		for _, shell := range family.shells {
			ran++

			shellJoins(t, shell, family.flags, text, func(folder string) string {
				return strings.Replace(pastedLine, "FOLDER", family.quote(folder), 1) +
					" --yes --name studio"
			})
			shellRefusesPlaceholder(t, shell, family.flags, text, pastedLine+" --yes --name studio")
			shellJoins(t, shell, family.flags, text, func(folder string) string {
				return family.program + " worker join --yes --name studio --data-dir " +
					family.quote(folder) + " --token " + text
			})
		}
	}

	if ran == 0 {
		t.Fatal("found no shell")
	}
}

// runInShell runs line in shell with extraEnv and returns stdout, stderr, and any error.
func runInShell(
	t *testing.T, shell string, flags []string, line, home string, extraEnv ...string,
) (string, string, error) {
	t.Helper()

	var out, stderr strings.Builder

	// Not exec.Command, which the linter refuses for a path in a variable.
	cmd := new(exec.Cmd)
	cmd.Path = shell
	cmd.Args = append(append([]string{shell}, flags...), line)

	// On Windows, Bazel starts a test without PATHEXT, which a person's shell has. PowerShell
	// then sets it to .CPL alone, takes an .exe for a document, and doesn't run it as a
	// program. The other shells don't read it.
	cmd.Env = append(os.Environ(), asProgram+"=1", "HOME="+home, "PATHEXT=.COM;.EXE;.BAT;.CMD")
	cmd.Env = append(cmd.Env, extraEnv...)
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err := cmd.Run()

	return strings.ReplaceAll(out.String(), "\r\n", "\n"), stderr.String(), err
}

// shellJoins pastes a command with a real folder into shell and checks that it reaches
// the stand-in worker without using the folder environment variable.
func shellJoins(
	t *testing.T, shell string, flags []string, text string, makeLine func(folder string) string,
) {
	t.Helper()

	stand := start(t)
	out, stderr, err := runInShell(t, shell, flags, makeLine(stand.folder), stand.folder)

	wantOut := "Server:        " + address + "\nTrust domain:  " + domain + "\n" +
		"Joined " + domain + " as studio.\n"
	wantReq := `POST /api/v1/admin/join {"joinString":"` + text + `","name":"studio"}`
	requests := stand.got()

	if err != nil || out != wantOut || stderr != "" ||
		len(requests) != 1 || requests[0] != wantReq {
		t.Errorf("%s: %v, stdout %q, stderr %q, requests %q",
			filepath.Base(shell), err, out, stderr, requests)

		return
	}

	t.Logf("%s joined the worker", filepath.Base(shell))
}

// shellRefusesPlaceholder pastes the printed command with FOLDER left in place and checks
// that it is refused before anything goes to the worker.
func shellRefusesPlaceholder(t *testing.T, shell string, flags []string, text, line string) {
	t.Helper()

	stand := start(t)
	out, stderr, err := runInShell(t, shell, flags, line, stand.folder, variable+"="+stand.folder)

	if err == nil || !strings.Contains(stderr, notAbsolute) ||
		strings.Contains(out+stderr, text) || stand.got() != nil {
		t.Errorf("%s: %v, stdout %q, stderr %q, requests %q",
			filepath.Base(shell), err, out, stderr, stand.got())

		return
	}

	t.Logf("%s refused FOLDER", filepath.Base(shell))
}
