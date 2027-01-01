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
	"strconv"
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
	// goneLimit caps how long a test waits for a killed child process to disappear.
	goneLimit = 10 * time.Second
	// gonePoll is how often a test checks whether a killed child process has exited.
	gonePoll = 10 * time.Millisecond
	// firstStartLimit caps the first start of Windows PowerShell in TestShells. It's longer
	// than limit, which stays the cap of each case, because a fresh CI runner can be slow to
	// start a program that it hasn't loaded yet. It also leaves a case its limit within the
	// test program's -test.timeout of 150s.
	firstStartLimit = 90 * time.Second
)

func TestMain(m *testing.M) {
	if os.Getenv(hangProgram) != "" {
		_, _ = fmt.Fprintf(os.Stdout, "pid=%d\nstarted stdout\n", os.Getpid())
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

// isWindowsBashLauncher reports whether path is Windows's built-in bash.exe launcher
// under SYSTEMROOT, which only starts a Linux that CI lacks.
func isWindowsBashLauncher(path string) bool {
	system := strings.ToLower(os.Getenv("SYSTEMROOT"))
	if system == "" {
		return false
	}

	sep := string(os.PathSeparator)
	prefix := strings.TrimRight(filepath.Clean(system), sep) + sep

	return strings.HasPrefix(strings.ToLower(filepath.Clean(path)), prefix) &&
		strings.EqualFold(filepath.Base(path), "bash.exe")
}

// installed returns the unique paths of the shells that this computer has among names.
// It leaves out the bash that Windows has in its own folder, which only starts a Linux
// that CI lacks.
func installed(names ...string) []string {
	var (
		found []string
		seen  []os.FileInfo
	)

	for _, name := range names {
		if name == "" {
			continue
		}

		path, err := exec.LookPath(name)
		if err != nil || isWindowsBashLauncher(path) {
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
		Args:   []string{noun, "token", "create", "--format=human"},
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
	return first + "; if (-not $? -or $LASTEXITCODE -ne 0) { exit 1 }; " + second +
		"; if (-not $? -or $LASTEXITCODE -ne 0) { exit 1 }"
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

			// This runs before the shell's cases, which wait for this function to return.
			if isWindowsPowerShell(shell) {
				startOnce(t, shell, family.flags)
			}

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

// startOnce starts shell with nothing to do, in the environment of the cases, and logs how
// long that took. When a case later runs out of time, the log then tells a slow start on
// the runner apart from a hang of the case's own line.
func startOnce(t *testing.T, shell string, flags []string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), firstStartLimit)
	defer cancel()

	var out, stderr strings.Builder

	begin := time.Now()
	err := runShell(ctx, &out, &stderr, shell, flags, "exit", t.TempDir())
	took := time.Since(begin)

	if err != nil {
		t.Fatalf("the first start of %s, with nothing to do, failed after %s (limit %s): "+
			"%v, stdout %q, stderr %q",
			filepath.Base(shell), took, firstStartLimit, err, out.String(), stderr.String())
	}

	t.Logf("the first start of %s, with nothing to do, took %s", filepath.Base(shell), took)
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

// isWindowsPowerShell reports whether shell is Windows PowerShell, not pwsh.
func isWindowsPowerShell(shell string) bool {
	return strings.EqualFold(filepath.Base(shell), "powershell.exe")
}

// shellEnv builds the child environment for shell under home.
func shellEnv(base []string, shell, home string, extra ...string) []string {
	// On Windows, Bazel starts a test without PATHEXT, which a person's shell has. PowerShell
	// then sets it to .CPL alone, takes an .exe for a document, and doesn't run it as a
	// program. The other shells don't read it.
	env := append(slices.Clip(base), asProgram+"=1", "HOME="+home, "PATHEXT=.COM;.EXE;.BAT;.CMD")

	// Bazel also strips PSModulePath and PSModuleAnalysisCachePath. Without a cache, Windows
	// PowerShell 5.1 scans every installed module in Program Files before autoloading
	// Microsoft.PowerShell.Utility for echo. A path without System32's Modules keeps it from
	// prepending Program Files while built-in Utility commands still resolve.
	if isWindowsPowerShell(shell) {
		env = append(env, "PSModulePath="+filepath.Join(home, "psmodules"))
	}

	return append(env, extra...)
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
	cmd.Env = shellEnv(os.Environ(), shell, home, extraEnv...)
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
		return fmt.Errorf("%s timed out running %s: %w",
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
	if !w.signaled && strings.Contains(w.normalized(), w.want) {
		w.signaled = true
		close(w.ready)
	}

	return len(data), nil
}

func (w *watchWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.normalized()
}

func (w *watchWriter) normalized() string {
	return strings.ReplaceAll(w.buf.String(), "\r\n", "\n")
}

// firstShell returns the first installed shell and its family.
func firstShell(t *testing.T) (string, shellFamily) {
	t.Helper()

	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	for _, family := range shellFamilies(program) {
		if len(family.shells) > 0 {
			return family.shells[0], family
		}
	}

	var empty shellFamily

	t.Fatal("found no shell")

	return "", empty
}

// parseChildPID extracts the child process ID written as "pid=<id>\n" in output.
func parseChildPID(t *testing.T, output string) int {
	t.Helper()

	_, rest, ok := strings.Cut(output, "pid=")
	if !ok {
		t.Fatalf("missing child pid in output %q", output)
	}

	digits, _, _ := strings.Cut(rest, "\n")

	pid, err := strconv.Atoi(strings.TrimSpace(digits))
	if err != nil || pid <= 0 {
		t.Fatalf("invalid child pid %q in output %q: %v", digits, output, err)
	}

	return pid
}

// trackChild confirms the child process is running, returns its identity, and registers
// cleanup to kill it if the same process is still alive when the test finishes.
func trackChild(t *testing.T, pid int) string {
	t.Helper()

	identity, err := process.Identity(t.Context(), pid)
	if err != nil {
		t.Fatalf("child process %d is not running: %v", pid, err)
	}

	t.Cleanup(func() {
		now, idErr := process.Identity(context.WithoutCancel(t.Context()), pid)
		if idErr != nil || now != identity {
			return
		}

		proc, findErr := os.FindProcess(pid)
		if findErr == nil {
			_ = proc.Kill()
		}
	})

	return identity
}

// waitChildGone fails the test unless the process identified by pid and identity exits.
func waitChildGone(t *testing.T, pid int, identity string) {
	t.Helper()

	for end := time.Now().Add(goneLimit); ; {
		now, err := process.Identity(context.WithoutCancel(t.Context()), pid)
		if errors.Is(err, process.ErrGone) || (err == nil && now != identity) {
			return
		}

		if time.Now().After(end) {
			t.Fatalf("child process %d (%s) still running after timeout: now %q, err %v",
				pid, identity, now, err)
		}

		time.Sleep(gonePoll)
	}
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

// assertShellTimeout cancels a hung shell run and checks that the child process ends,
// the error names the shell and command, and partial output is kept.
func assertShellTimeout(t *testing.T, shell string, flags []string, line string) {
	t.Helper()

	const (
		startedOut = "started stdout\n"
		startedErr = "started stderr\n"
	)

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

	childPID := parseChildPID(t, out.String())
	identity := trackChild(t, childPID)

	cancel(context.DeadlineExceeded)

	select {
	case <-done:
	case <-time.After(limit):
		t.Fatalf("shell %s did not exit after timeout", filepath.Base(shell))
	}

	waitChildGone(t, childPID, identity)

	if runErr == nil || !errors.Is(runErr, context.DeadlineExceeded) ||
		!strings.Contains(runErr.Error(), filepath.Base(shell)) ||
		!strings.Contains(runErr.Error(), line) ||
		!strings.Contains(out.String(), startedOut) ||
		!strings.Contains(stderr.String(), startedErr) {
		t.Errorf("got err %v, stdout %q, stderr %q", runErr, out.String(), stderr.String())
	}
}

// A hung shell and its child process end when the shell's time limit expires, and the
// error names the shell and command while keeping the output written so far.
func TestShellTimeout(t *testing.T) {
	t.Parallel()

	shell, family := firstShell(t)

	for name, line := range map[string]string{
		"program":                family.chain(family.program, "echo done"),
		"command with backslash": family.chain(family.program+" "+family.quote(`a\b`), "echo done"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assertShellTimeout(t, shell, family.flags, line)
		})
	}
}

// watchWriter signals ready when output uses Windows CRLF line endings, even split across writes.
func TestWatchWriterCRLF(t *testing.T) {
	t.Parallel()

	writer := newWatchWriter("started stdout\n")

	for _, chunk := range []string{"pid=42\r\n", "started stdout\r", "\n"} {
		_, err := io.WriteString(writer, chunk)
		if err != nil {
			t.Fatal(err)
		}
	}

	select {
	case <-writer.ready:
	default:
		t.Fatalf("watchWriter did not signal ready for %q", writer.String())
	}

	if got := writer.String(); got != "pid=42\nstarted stdout\n" {
		t.Errorf("got %q", got)
	}
}

// installed returns each executable at most once, even if named by two paths.
func TestInstalledDeduplicates(t *testing.T) {
	t.Parallel()

	shell, _ := firstShell(t)
	sep := string(os.PathSeparator)
	alt := strings.TrimRight(filepath.Dir(shell), sep) + sep + "." + sep + filepath.Base(shell)

	shells := installed("", shell, alt, shell)
	if len(shells) != 1 {
		t.Errorf("installed(%q, %q) = %q; want 1 shell", shell, alt, shells)
	}
}

// shellEnv scopes PSModulePath only for Windows PowerShell 5.1.
func TestShellEnvPowerShell(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	want := "PSModulePath=" + filepath.Join(home, "psmodules")
	psEnv := shellEnv(nil, filepath.Join("v1.0", "PowerShell.EXE"), home)

	if !slices.Contains(psEnv, want) {
		t.Errorf("powershell.exe env missing %q: %q", want, psEnv)
	}

	for _, other := range []string{"sh", "pwsh", "pwsh.exe"} {
		if env := shellEnv(nil, other, home); slices.Contains(env, want) {
			t.Errorf("%s env unexpectedly set %q", other, want)
		}
	}
}
