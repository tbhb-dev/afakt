// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	// asProgram makes the test's program run the worker commands, for a shell to start it.
	asProgram = "AFAKT_TEST_WORKER_PROGRAM"
	// hangProgram makes the test's program print partial output and sleep, to test timeouts.
	hangProgram = "AFAKT_TEST_WORKER_HANG"
	// pipeDelay caps how long Cmd.Wait waits for a child's output pipes after cancellation.
	pipeDelay = 2 * time.Second
)

func TestMain(m *testing.M) {
	if os.Getenv(hangProgram) != "" {
		_, _ = io.WriteString(os.Stdout, "started stdout\n")
		_, _ = io.WriteString(os.Stderr, "started stderr\n")

		time.Sleep(time.Hour)
		os.Exit(0)
	}

	if os.Getenv(asProgram) == "" {
		os.Exit(m.Run())
	}

	proc := cli.Current("dev")
	err := command(proc, trusted, nil).Execute()
	os.Exit(cli.Exit(err, proc.Stderr, cli.OutputMode{Format: "", Agent: false}))
}

// installed returns the unique paths of the shells that this computer has among names.
// It leaves out the bash that Windows has in its own folder, which only starts a Linux
// that CI lacks.
func installed(names ...string) []string {
	var (
		found []string
		seen  []os.FileInfo
	)

	system := strings.ToLower(os.Getenv("SYSTEMROOT"))

	for _, name := range names {
		if name == "" {
			continue
		}

		path, err := exec.LookPath(name)
		launcher := system != "" && strings.HasPrefix(strings.ToLower(path), system) &&
			strings.EqualFold(filepath.Base(path), "bash.exe")

		if err != nil || launcher {
			continue
		}

		info, statErr := os.Stat(path)
		if statErr == nil && slices.ContainsFunc(seen, func(prev os.FileInfo) bool {
			return os.SameFile(prev, info)
		}) {
			continue
		}

		if statErr == nil {
			seen = append(seen, info)
		}

		found = append(found, path)
	}

	return found
}

// windowsPowerShell returns Windows PowerShell's full path when SYSTEMROOT is set,
// because Bazel's PATH on Windows can omit it.
func windowsPowerShell() string {
	root := os.Getenv("SYSTEMROOT")
	if root == "" {
		return ""
	}

	return filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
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

	proc := cli.Process{
		Args:   []string{noun, "token", "create", asPlain},
		Stdin:  strings.NewReader(""),
		Stdout: &out, Stderr: &stderr, Version: release,
		LookupEnv: func(string) (string, bool) { return "", false },
	}
	root := new(cobra.Command)
	root.Use, root.SilenceErrors, root.SilenceUsage = "afakt", true, true
	root.SetArgs(proc.Args)
	root.SetOut(proc.Stdout)
	root.SetErr(proc.Stderr)
	output := cli.RegisterOutputFlags(root, "AFAKT_TEST_")
	root.AddCommand(worker.NewCmdWorker(worker.Options{
		Client: func() (*sdk.Client, error) {
			var cfg sdk.Config

			cfg.Address = server.URL

			return sdk.New(cfg)
		},
		Process: proc, Output: output, Worker: nil, FolderVariable: "", Terminal: nil,
		ServerFlags: func() string { return "" },
	}))

	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()

	err := root.ExecuteContext(ctx)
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

func posixChain(first, second string) string { return first + " && " + second }

func powerChain(first, second string) string {
	return first + "; if ($LASTEXITCODE -ne 0) { exit 1 }; " + second +
		"; if ($LASTEXITCODE -ne 0) { exit 1 }"
}

type shellFamily struct {
	shells  []string
	flags   []string
	program string
	quote   func(string) string
	chain   func(first, second string) string
}

func shellFamilies(program string) []shellFamily {
	return []shellFamily{
		// Also on Windows, where sh and bash read what a POSIX shell reads.
		{installed("sh"), []string{"-c"}, posixQuote(program), posixQuote, posixChain},
		{
			installed("bash"),
			[]string{"--noprofile", "--norc", "-c"},
			posixQuote(program), posixQuote, posixChain,
		},
		{installed("zsh"), []string{"-f", "-c"}, posixQuote(program), posixQuote, posixChain},
		{
			installed("pwsh", "powershell", windowsPowerShell()),
			[]string{"-NoProfile", "-NonInteractive", "-Command"},
			"& " + powerQuote(program),
			powerQuote,
			powerChain,
		},
	}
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
	ran := 0

	for _, family := range shellFamilies(program) {
		pastedLine := strings.Replace(printed, " | afakt ", " | "+family.program+" ", 1)

		for _, shell := range family.shells {
			ran++

			if ran == 1 {
				t.Run("placeholder/"+filepath.Base(shell), func(t *testing.T) {
					t.Parallel()

					shellRefusesPlaceholder(t, shell, family.flags, text,
						pastedLine+" --yes --name studio")
				})
			}

			t.Run(filepath.Base(shell), func(t *testing.T) {
				t.Parallel()

				shellJoinsBoth(t, shell, family, text, pastedLine)
			})
		}
	}

	if ran == 0 {
		t.Fatal("found no shell")
	}
}

// runInShell runs line in shell with extraEnv within limit and returns stdout, stderr,
// and any error.
func runInShell(
	t *testing.T, shell string, flags []string, line, home string, extraEnv ...string,
) (string, string, error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()

	var out, stderr strings.Builder

	err := runShell(ctx, &out, &stderr, shell, flags, line, home, extraEnv...)

	return strings.ReplaceAll(out.String(), "\r\n", "\n"),
		strings.ReplaceAll(stderr.String(), "\r\n", "\n"), err
}

// runShell runs line in shell under ctx, ending the shell and its child processes when
// ctx ends, and writing stdout and stderr to out and errOut.
func runShell(
	ctx context.Context, out, errOut io.Writer,
	shell string, flags []string, line, home string, extraEnv ...string,
) error {
	// An empty literal attaches ctx so Cancel and WaitDelay fire on timeout, while
	// avoiding the linter's rule on a variable command path.
	cmd := exec.CommandContext(ctx, "")
	cmd.Path = shell
	cmd.Args = append(append([]string{shell}, flags...), line)

	// On Windows, Bazel starts a test without PATHEXT, which a person's shell has. PowerShell
	// then sets it to .CPL alone, takes an .exe for a document, and doesn't run it as a
	// program. The other shells don't read it.
	cmd.Env = append(os.Environ(), asProgram+"=1", "HOME="+home, "PATHEXT=.COM;.EXE;.BAT;.CMD")
	cmd.Env = append(cmd.Env, extraEnv...)
	cmd.Stdout, cmd.Stderr = out, errOut
	cmd.WaitDelay = pipeDelay
	process.Group(cmd)

	err := process.Start(cmd)
	if err == nil {
		// End any remaining child processes and release the Windows job handle.
		defer func() { _ = process.KillGroup(context.WithoutCancel(ctx), cmd.Process.Pid) }()

		err = cmd.Wait()
	}

	if ctx.Err() != nil {
		return fmt.Errorf("%s timed out running %q: %w",
			filepath.Base(shell), line, errors.Join(context.Cause(ctx), err))
	}

	if err != nil {
		return fmt.Errorf("run %s: %w", filepath.Base(shell), err)
	}

	return nil
}

// shellJoinsBoth runs the printed command and --token in one start of shell and checks
// that both reach the stand-in worker without using the folder environment variable.
func shellJoinsBoth(t *testing.T, shell string, family shellFamily, text, pastedLine string) {
	t.Helper()

	stand := start(t)
	pastedJoin := strings.Replace(pastedLine, "FOLDER", family.quote(stand.folder), 1) +
		" --yes --name studio"
	tokenJoin := family.program + " worker join --yes --name studio --data-dir " +
		family.quote(stand.folder) + " --token " + text
	line := family.chain(pastedJoin, tokenJoin)

	out, stderr, err := runInShell(t, shell, family.flags, line, stand.folder)

	wantOne := "Server:        " + address + "\nTrust domain:  " + domain + "\n" +
		"Joined " + domain + " as studio.\n"
	wantReq := `POST /api/v1/admin/join {"joinString":"` + text + `","name":"studio"}`
	requests := stand.got()

	if err != nil || out != wantOne+wantOne || stderr != "" ||
		len(requests) != 2 || requests[0] != wantReq || requests[1] != wantReq {
		t.Errorf("%s (%q): %v, stdout %q, stderr %q, requests %q",
			filepath.Base(shell), line, err, out, stderr, requests)

		return
	}

	t.Logf("%s joined the worker with the printed command and --token", filepath.Base(shell))
}

// shellRefusesPlaceholder pastes the printed command with FOLDER left in place and checks
// that it is refused before anything goes to the worker.
func shellRefusesPlaceholder(t *testing.T, shell string, flags []string, text, line string) {
	t.Helper()

	stand := start(t)
	out, stderr, err := runInShell(t, shell, flags, line, stand.folder, variable+"="+stand.folder)

	if err == nil || errors.Is(err, context.DeadlineExceeded) ||
		!strings.Contains(stderr, notAbsolute) ||
		strings.Contains(out+stderr, text) || stand.got() != nil {
		t.Errorf("%s (%q): %v, stdout %q, stderr %q, requests %q",
			filepath.Base(shell), line, err, out, stderr, stand.got())

		return
	}

	t.Logf("%s refused FOLDER", filepath.Base(shell))
}

// watchWriter records output and closes ready once want has been written.
type watchWriter struct {
	mu       sync.Mutex
	buf      strings.Builder
	want     string
	ready    chan struct{}
	signaled bool
}

func newWatchWriter(want string) *watchWriter {
	return &watchWriter{
		mu: sync.Mutex{}, buf: strings.Builder{},
		want: want, ready: make(chan struct{}), signaled: false,
	}
}

func (w *watchWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	_, _ = w.buf.Write(data)
	if !w.signaled && strings.Contains(w.buf.String(), w.want) {
		w.signaled = true
		close(w.ready)
	}

	return len(data), nil
}

func (w *watchWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return strings.ReplaceAll(w.buf.String(), "\r\n", "\n")
}

// firstShell returns the first installed shell, its flags, and its invocation of program.
func firstShell(t *testing.T) (string, []string, string) {
	t.Helper()

	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	for _, family := range shellFamilies(program) {
		if len(family.shells) > 0 {
			return family.shells[0], family.flags, family.program
		}
	}

	t.Fatal("found no shell")

	return "", nil, ""
}

// awaitWriters waits until every writer has received its marker, failing if the shell
// exits early or exceeds limit.
func awaitWriters(t *testing.T, done <-chan struct{}, runErr *error, writers ...*watchWriter) {
	t.Helper()

	for _, writer := range writers {
		select {
		case <-writer.ready:
		case <-done:
			t.Fatalf(
				"ended before writing %q: %v, output %q",
				writer.want,
				*runErr,
				writer.String(),
			)
		case <-time.After(limit):
			t.Fatalf("never printed %q: output %q", writer.want, writer.String())
		}
	}
}

// A hung shell and its child process end when the shell's time limit expires, and the
// error names the shell and command while keeping the output written so far.
func TestShellTimeout(t *testing.T) {
	t.Parallel()

	const (
		startedOut = "started stdout\n"
		startedErr = "started stderr\n"
	)

	shell, flags, line := firstShell(t)
	home := t.TempDir()
	out, stderr := newWatchWriter(startedOut), newWatchWriter(startedErr)

	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)

	var runErr error

	done := make(chan struct{})

	go func() {
		defer close(done)

		runErr = runShell(ctx, out, stderr, shell, flags, line, home, hangProgram+"=1")
	}()

	t.Cleanup(func() {
		cancel(context.DeadlineExceeded)
		<-done
	})

	awaitWriters(t, done, &runErr, out, stderr)
	cancel(context.DeadlineExceeded)

	select {
	case <-done:
	case <-time.After(limit):
		t.Fatalf("shell %s did not exit after timeout", filepath.Base(shell))
	}

	if runErr == nil || !errors.Is(runErr, context.DeadlineExceeded) ||
		!strings.Contains(runErr.Error(), filepath.Base(shell)) ||
		!strings.Contains(runErr.Error(), line) ||
		!strings.Contains(out.String(), startedOut) ||
		!strings.Contains(stderr.String(), startedErr) {
		t.Errorf("got err %v, stdout %q, stderr %q", runErr, out.String(), stderr.String())
	}
}

// installed returns each executable at most once, even if named by two paths.
func TestInstalledDeduplicates(t *testing.T) {
	t.Parallel()

	shells := installed("sh", "sh")
	if len(shells) > 1 {
		t.Errorf("got duplicate shells: %q", shells)
	}
}
