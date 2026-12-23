// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package launch_test

import (
	"bufio"
	"debug/elf"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/guest/launch"
)

// The errors.Is call below compares errno values.
var _ error = syscall.Errno(0)

// launcher is the built program.
func launcher(t *testing.T) string {
	t.Helper()

	path, err := filepath.Abs(os.Getenv("AFAKT_LAUNCH"))
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func request(t *testing.T, dir string, command ...string) string {
	t.Helper()

	data, err := json.Marshal(launch.Request{Dir: dir, Command: command})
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

	err := os.WriteFile(path, []byte(content), mode)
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

	for name, test := range map[string]struct {
		args []string
		path string
		code int
		line string
	}{
		"command's own":       {args: []string{request(t, dir, "sh", "-c", "exit 7")}, path: "/bin", code: 7},
		"no argument":         {code: 125, line: "want 1 argument"},
		"not JSON":            {args: []string{"sh"}, code: 125, line: "invalid request"},
		"unknown member":      {args: []string{`{"dir":"/","command":["sh"],"rules":[]}`}, code: 125, line: "rules"},
		"no command":          {args: []string{request(t, dir)}, code: 125, line: "required"},
		"not executable":      {args: []string{request(t, dir, "denied/tool")}, code: 126, line: "permission denied"},
		"only in PATH denied": {args: []string{request(t, dir, "tool")}, path: denied, code: 126, line: "permission denied"},
		"later in PATH":       {args: []string{request(t, dir, "tool")}, path: denied + ":" + allowed, code: 3},
		"relative PATH":       {args: []string{request(t, dir, "tool")}, path: "allowed", code: 3},
		"folder as program":   {args: []string{request(t, dir, "./allowed")}, code: 126, line: "permission denied"},
		"no interpreter":      {args: []string{request(t, dir, "no-interpreter")}, path: dir, code: 126, line: "no-interpreter"},
		"no format":           {args: []string{request(t, dir, "./no-format")}, code: 126, line: "exec format error"},
		"no program":          {args: []string{request(t, dir, "missing")}, path: "/bin", code: 127, line: "not found: missing"},
		"no named program":    {args: []string{request(t, dir, "./missing")}, code: 127, line: "not found"},
		"no PATH":             {args: []string{request(t, dir, "sh")}, code: 127, line: "not found: sh"},
		"no folder":           {args: []string{request(t, dir+"/missing", "/bin/sh")}, code: 127, line: "working folder"},
		"file as folder":      {args: []string{request(t, dir+"/no-format", "/bin/sh")}, code: 127, line: "working folder"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cmd := exec.CommandContext(t.Context(), launcher(t), test.args...)
			cmd.Env = []string{"PATH=" + test.path}

			code, _, stderr := run(t, cmd)
			if code != test.code || !strings.Contains(stderr, test.line) {
				t.Errorf("exit code %d with %q, want %d with %q", code, stderr, test.code, test.line)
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

	const script = `pwd -P; echo "$GREETING"; for fd in 3 4; do [ -e /proc/self/fd/$fd ] && echo "$fd open"; done; cat`

	cmd := exec.CommandContext(t.Context(), launcher(t), request(t, dir, "/bin/sh", "-c", script))
	cmd.Env = []string{"GREETING=hello", "PATH=/usr/bin:/bin"}
	cmd.ExtraFiles = []*os.File{file, file}
	cmd.Stdin = strings.NewReader("input\n")

	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := run(t, cmd)
	if want := real + "\nhello\ninput\n"; code != 0 || stdout != want {
		t.Errorf("exit code %d with output %q and %q, want %q", code, stdout, stderr, want)
	}
}

func TestSignalReachesCommand(t *testing.T) {
	t.Parallel()

	const script = `trap 'exit 42' TERM; echo $$; while :; do sleep 0.1; done`

	cmd := exec.CommandContext(t.Context(), launcher(t), request(t, "/", "/bin/sh", "-c", script))
	cmd.Env = []string{"PATH=/usr/bin:/bin"}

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

	program, err := elf.Open(launcher(t))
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
func TestRootWithoutShellOrLibc(t *testing.T) { //nolint:paralleltest
	root := t.TempDir()

	source, err := os.Open(launcher(t))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = source.Close() })

	target, err := os.OpenFile(filepath.Join(root, "launch"), os.O_CREATE|os.O_WRONLY, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	_, err = io.Copy(target, source)
	if err = errors.Join(err, target.Close()); err != nil {
		t.Fatal(err)
	}

	// The command is a second launcher, which shows that it ran by its message.
	cmd := exec.CommandContext(t.Context(), "/launch", request(t, "/", "launch", request(t, "/", "absent")))
	cmd.Env = []string{"PATH=/"}
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Chroot:      root,
		Cloneflags:  syscall.CLONE_NEWUSER,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}},
	}

	var stderr strings.Builder

	cmd.Stderr = &stderr

	err = cmd.Run()
	if errors.Is(err, syscall.EPERM) {
		t.Skip("this kernel refuses user namespaces:", err)
	}

	if code := cmd.ProcessState.ExitCode(); code != 127 || !strings.Contains(stderr.String(), "not found: absent") {
		t.Errorf("exit code %d with %q and error %v", code, stderr.String(), err)
	}
}
