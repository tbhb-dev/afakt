// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package entrypoint_test

import (
	"bufio"
	"debug/elf"
	"encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/entrypoint"
)

// The errors.Is call below compares errno values.
var _ error = syscall.Errno(0)

// launcher is the built program, which the tests run as a guest would.
func launcher() string { return os.Getenv("AFAKT_LAUNCH") }

// command runs the launcher with PATH set to path and nothing else.
func command(t *testing.T, path string, args ...string) *exec.Cmd {
	t.Helper()

	//nolint:gosec // The test built the program.
	cmd := exec.CommandContext(t.Context(), launcher(), args...)
	cmd.Env = []string{"PATH=" + path}

	return cmd
}

func request(t *testing.T, dir string, command ...string) string {
	t.Helper()

	return encode(t, entrypoint.Request{Dir: dir, Command: command, Landlock: nil, Terminal: false})
}

func encode(t *testing.T, request entrypoint.Request) string {
	t.Helper()

	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func run(t *testing.T, cmd *exec.Cmd) (int, string, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err := cmd.Run()

	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}

	return cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()
}

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()

	err := os.WriteFile(path, []byte(content), mode) //nolint:gosec // A test's own path.
	if err != nil {
		t.Fatal(err)
	}
}

func TestExitCodes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	denied, allowed := filepath.Join(dir, "denied"), filepath.Join(dir, "allowed")

	for _, folder := range []string{denied, allowed} {
		err := os.Mkdir(folder, 0o700)
		if err != nil {
			t.Fatal(err)
		}
	}

	write(t, filepath.Join(denied, "tool"), "#!/bin/sh\nexit 1\n", 0o600)
	write(t, filepath.Join(allowed, "tool"), "#!/bin/sh\nexit 3\n", 0o700)
	write(t, filepath.Join(dir, "no-interpreter"), "#!/missing/shell\n", 0o700)
	write(t, filepath.Join(dir, "no-format"), "exit 0\n", 0o700)

	const (
		refused  = "permission denied"
		relative = `{"dir":"/","command":["sh"],"landlock":{"rules":"launch","home":"a"}}`
		// /proc/self is a link on every system.
		linked = `{"dir":"/","command":["sh"],"landlock":{"rules":"launch","home":"/proc/self"}}`
	)

	for name, test := range map[string]struct {
		args []string
		path string
		code int
		line string
	}{
		"linked write path": {[]string{linked}, "", 125, "is a link"},
		"command's own":     {[]string{request(t, dir, "sh", "-c", "exit 7")}, "/bin", 7, ""},
		"no argument":       {nil, "", 125, "want 1 argument"},
		"not JSON":          {[]string{"sh"}, "", 125, "invalid request"},
		"unknown member":    {[]string{`{"dir":"/","command":["sh"],"limits":[]}`}, "", 125, "limits"},
		"unknown rules":     {[]string{`{"dir":"/","command":["sh"],"landlock":{}}`}, "", 125, "known rules"},
		"relative folder":   {[]string{relative}, "", 125, "absolute paths"},
		"no command":        {[]string{request(t, dir)}, "", 125, "required"},
		"not executable":    {[]string{request(t, dir, "denied/tool")}, "", 126, refused},
		"denied in PATH":    {[]string{request(t, dir, "tool")}, denied, 126, refused},
		"later in PATH":     {[]string{request(t, dir, "tool")}, denied + ":" + allowed, 3, ""},
		"relative PATH":     {[]string{request(t, dir, "tool")}, "allowed", 3, ""},
		"folder as program": {[]string{request(t, dir, "./allowed")}, "", 126, refused},
		"no interpreter":    {[]string{request(t, dir, "no-interpreter")}, dir, 126, "interpreter or loader"},
		"no format":         {[]string{request(t, dir, "./no-format")}, "", 126, "exec format error"},
		"no program":        {[]string{request(t, dir, "missing")}, "/bin", 127, "not found: missing"},
		"no named program":  {[]string{request(t, dir, "./missing")}, "", 127, "not found"},
		"no PATH":           {[]string{request(t, dir, "sh")}, "", 127, "not found: sh"},
		"no folder":         {[]string{request(t, dir+"/missing", "/bin/sh")}, "", 127, "working folder"},
		"file as folder":    {[]string{request(t, dir+"/no-format", "/bin/sh")}, "", 127, "working folder"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			code, _, stderr := run(t, command(t, test.path, test.args...))
			if code != test.code || !strings.Contains(stderr, test.line) {
				t.Errorf("got %d and %q, want %d and %q", code, stderr, test.code, test.line)
			}
		})
	}
}

func TestCommandGetsFolderEnvironmentAndOnlyStandardFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	file, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = file.Close() })

	const script = `pwd -P; echo "$GREETING"
for fd in 3 4; do [ -e /proc/self/fd/$fd ] && echo "$fd open"; done; cat`

	cmd := command(t, "/usr/bin:/bin", request(t, dir, "/bin/sh", "-c", script))
	cmd.Env = append(cmd.Env, "GREETING=hello")
	cmd.ExtraFiles = []*os.File{file, file}
	cmd.Stdin = strings.NewReader("input\n")

	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := run(t, cmd)
	if want := resolved + "\nhello\ninput\n"; code != 0 || stdout != want {
		t.Errorf("exit code %d with output %q and %q, want %q", code, stdout, stderr, want)
	}
}

func TestSignalReachesCommand(t *testing.T) {
	t.Parallel()

	const script = `trap 'exit 42' TERM; echo $$; while :; do sleep 0.1; done`

	cmd := command(t, "/usr/bin:/bin", request(t, "/", "/bin/sh", "-c", script))

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}

	// The command is the launcher's own process, with nothing in between.
	if want := strconv.Itoa(cmd.Process.Pid) + "\n"; line != want {
		t.Errorf("command has process ID %q, want %q", line, want)
	}

	err = cmd.Process.Signal(syscall.SIGTERM)
	if err != nil {
		t.Fatal(err)
	}

	_ = cmd.Wait()

	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Errorf("exit code %d, want 42", code)
	}
}

// A static program asks the image for no loader and no library.
func TestLauncherIsStatic(t *testing.T) {
	t.Parallel()

	program, err := elf.Open(launcher())
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = program.Close() }()

	if program.Section(".interp") != nil || program.SectionByType(elf.SHT_DYNAMIC) != nil {
		t.Error("the launcher needs a loader")
	}
}

// The root folder holds the launcher alone: no shell, no libc, no /proc.
//
// It isn't parallel: a fork by another test while it writes the copy would
// make the copy's execve fail with "text file busy".
func TestRootWithoutShellOrLibc(t *testing.T) { //nolint:paralleltest // See above.
	root := t.TempDir()

	program, err := os.ReadFile(launcher())
	if err != nil {
		t.Fatal(err)
	}

	write(t, filepath.Join(root, "launch"), string(program), 0o700)

	// Root in a container can put a link to /etc where /var/tmp was.
	err = errors.Join(os.MkdirAll(root+"/etc", 0o700), os.Mkdir(root+"/var", 0o700),
		os.Symlink("/etc", root+"/var/tmp"))
	if err != nil {
		t.Fatal(err)
	}

	for arg, want := range map[string]struct {
		code int
		line string
	}{
		// The command is a second launcher, which shows that it ran by its message.
		request(t, "/", "launch", request(t, "/", "absent")):             {127, "not found: absent"},
		`{"dir":"/","command":["launch"],"landlock":{"rules":"launch"}}`: {125, "is a link: /var/tmp"},
	} {
		//nolint:gosec // The test's own argument.
		cmd := exec.CommandContext(t.Context(), "/launch", arg)
		cmd.Env = []string{"PATH=/"}
		cmd.Dir = "/"
		attr := new(syscall.SysProcAttr)
		attr.Chroot, attr.Cloneflags = root, syscall.CLONE_NEWUSER
		attr.UidMappings = []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}}
		attr.GidMappings = []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}}
		cmd.SysProcAttr = attr

		var stderr strings.Builder

		cmd.Stderr = &stderr

		err = cmd.Run()
		if errors.Is(err, syscall.EPERM) {
			t.Skip("this kernel refuses user namespaces:", err)
		}

		if code := cmd.ProcessState.ExitCode(); code != want.code ||
			!strings.Contains(stderr.String(), want.line) {
			t.Errorf("exit code %d with %q and error %v", code, stderr.String(), err)
		}
	}
}
