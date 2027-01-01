// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxysandbox_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/windows/proxysandbox"
)

const (
	// helper is the name of the copy of this program that tries what the proxy must not do. A sandboxed program gets
	// no argument and no variable of this process, so its name says what it is.
	helper  = "sandboxed-helper.exe"
	limited = 30 * time.Second
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// tries are the files that the helper reads, and the program that it starts. Shared is a file that every
// AppContainer may read, but not a less privileged one.
type tries struct {
	Home, Instance, Shared, Program string
	// What the supervisor has, and the computer's own loopback. Zero asks for no try.
	Of supervisorsOwn
	// NameServers are addresses to ask with DNS.
	NameServers []string
}

// found is what the helper could do, and where it ran.
type found struct {
	Home, Instance, Shared, Program bool
	Why                             string
	Variables                       []string
	Environment                     map[string]string
	TempWritable                    bool
	Socket                          string
	Folder                          string
	Of                              reached
	// Answered are the questions that a name server answered, each as a network and an address.
	Answered []string
}

func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) != helper {
		os.Exit(m.Run())
	}

	if try() != nil {
		os.Exit(3)
	}

	os.Exit(0)
}

func try() error {
	var asked tries

	err := json.UnmarshalRead(os.Stdin, &asked)
	if err != nil {
		return err
	}

	said := found{
		Home:         false,
		Instance:     false,
		Shared:       false,
		Program:      false,
		Why:          "",
		Variables:    nil,
		Environment:  map[string]string{},
		TempWritable: false,
		Socket:       "",
		Folder:       "",
		Of:           reach(asked.Of),
		Answered:     answeredBy(asked.NameServers),
	}
	_, err = os.ReadFile(asked.Home)
	said.Home = err == nil
	_, err = os.ReadFile(asked.Instance)
	said.Instance = err == nil
	_, err = os.ReadFile(asked.Shared)
	said.Shared = err == nil

	ctx, cancel := context.WithTimeout(context.Background(), limited)
	defer cancel()

	// What counts is whether Windows makes the process, which ends at once. It gets the helper's own handles, because
	// the sandbox refuses the null device, which would otherwise stop the start before Windows has judged it.
	started := exec.CommandContext(ctx, asked.Program, "/c", "exit")
	started.Stdin, started.Stdout, started.Stderr = os.Stdin, os.Stdout, os.Stderr
	failed := started.Start()
	said.Program = failed == nil

	if failed != nil {
		said.Why = failed.Error()
	} else {
		_ = started.Wait()
	}

	for _, variable := range os.Environ() {
		name, value, _ := strings.Cut(variable, "=")
		if name != "" { // Windows keeps hidden ones, such as =C:.
			said.Variables = append(said.Variables, name)
			said.Environment[strings.ToUpper(name)] = value
		}
	}

	temp, err := os.CreateTemp("", "afakt-sandbox-temp-*")
	if err == nil {
		tempPath := temp.Name()
		_ = temp.Close()
		_ = os.Remove(tempPath)
		said.TempWritable = true
	}

	packet, err := new(net.ListenConfig).ListenPacket(ctx, "udp4", ":0")
	if err != nil {
		said.Socket = err.Error()
	} else {
		_ = packet.Close()
	}

	said.Folder, err = os.Getwd()
	if err != nil {
		return err
	}

	return json.MarshalWrite(os.Stderr, said)
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// localAppData asks Windows for the user's LocalAppData folder rather than the environment.
func localAppData(t *testing.T) string {
	t.Helper()

	local, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	check(t, err)

	return local
}

// program is a copy of this program that acts as the helper.
func program(t *testing.T) string {
	t.Helper()

	self, err := os.Executable()
	check(t, err)

	content, err := os.ReadFile(self)
	check(t, err)

	copied := filepath.Join(t.TempDir(), helper)
	check(t, os.WriteFile(copied, content, 0o700))

	return copied
}

// files makes a file in the user's home and one in the folder of an instance.
func files(t *testing.T) tries {
	t.Helper()

	home, err := windows.GetCurrentProcessToken().GetUserProfileDirectory()
	check(t, err)

	secret, err := os.CreateTemp(home, "afakt-sandbox-test-*")
	check(t, err)
	t.Cleanup(func() { _ = os.Remove(secret.Name()) })
	check(t, secret.Close())

	instance := filepath.Join(t.TempDir(), "instance.json")
	check(t, os.WriteFile(instance, []byte("{}"), 0o600))

	system, err := windows.GetSystemDirectory()
	check(t, err)

	var none supervisorsOwn

	return tries{
		Home:        secret.Name(),
		Instance:    instance,
		Shared:      shared(t),
		Program:     filepath.Join(system, "cmd.exe"),
		Of:          none,
		NameServers: nil,
	}
}

// shared makes a file that every AppContainer may read.
func shared(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "shared")
	check(t, os.WriteFile(path, []byte("x"), 0o600))

	everyPackage, err := windows.StringToSid("S-1-15-2-1") // ALL APPLICATION PACKAGES
	check(t, err)

	descriptor, err := windows.GetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION,
	)
	check(t, err)

	before, _, err := descriptor.DACL()
	check(t, err)

	after, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.FILE_GENERIC_READ,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			MultipleTrustee: nil, MultipleTrusteeOperation: windows.NO_MULTIPLE_TRUSTEE,
			TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
			TrusteeValue: windows.TrusteeValueFromSID(everyPackage),
		},
	}}, before)
	check(t, err)
	check(
		t,
		windows.SetNamedSecurityInfo(
			path,
			windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION,
			nil,
			nil,
			after,
			nil,
		),
	)

	return path
}

// asked is the helper's input, with what it gets to try.
func asked(t *testing.T, what tries) *os.File {
	t.Helper()

	input, write, err := os.Pipe()
	check(t, err)
	t.Cleanup(func() { _ = input.Close() })

	check(t, json.MarshalWrite(write, what))
	check(t, write.Close())

	return input
}

func answer(t *testing.T, output []byte) found {
	t.Helper()

	var said found

	err := json.Unmarshal(output, &said)
	if err != nil {
		t.Fatalf("the helper said %q: %v", output, err)
	}

	return said
}

// name is an instance's ID that no other test run uses.
func name(label string) string {
	return "test_" + label + "_" + strconv.Itoa(os.Getpid())
}

// started runs the helper in the sandbox, and returns what it found.
func started(t *testing.T, sandbox *proxysandbox.Sandbox, what tries) found {
	t.Helper()

	output, log, err := os.Pipe()
	check(t, err)

	defer func() { _ = output.Close() }()

	process, err := sandbox.Start(asked(t, what), log)
	check(t, errors.Join(err, log.Close()))

	defer func() { _ = process.Kill() }()

	// An anonymous pipe has no deadline, so the end of the process bounds the read.
	stop := time.AfterFunc(limited, func() { _ = process.Kill() })
	defer stop.Stop()

	said, err := io.ReadAll(output)
	check(t, err)

	state, err := process.Wait()
	check(t, err)

	if !state.Success() {
		t.Fatalf("the helper ended with %v after %q", state, said)
	}

	return answer(t, said)
}

// Safety: the sandboxed program can't read a file of the user's or of its instance, and can't start a program. Without
// the sandbox, the same program does all three.
func TestSandboxRefusesFilesAndPrograms(t *testing.T) {
	t.Setenv("AFAKT_TEST_SECRET", "not for the sandbox")

	what, exe := files(t), program(t)

	open := unconfined(t.Context(), exe)
	open.Stdin = asked(t, what)

	said, err := open.StderrPipe()
	check(t, err)
	check(t, open.Start())

	output, err := io.ReadAll(said)
	check(t, errors.Join(err, open.Wait()))

	if free := answer(t, output); !free.Home || !free.Instance || !free.Shared || !free.Program {
		t.Fatalf("without the sandbox, the helper got %+v", free)
	}

	sandbox, err := proxysandbox.New(name("tries"), exe)
	if err != nil || sandbox == nil {
		t.Fatal(err)

		return
	}

	got := started(t, sandbox, what)
	check(t, sandbox.Delete())

	t.Log("in the sandbox, the start of a program failed with:", got.Why)

	if got.Home || got.Instance || got.Shared || got.Program {
		t.Errorf("in the sandbox, the helper got %+v", got)
	}

	system, err := windows.GetSystemDirectory()
	check(t, err)

	if !strings.EqualFold(got.Folder, system) {
		t.Errorf("the helper ran in %q", got.Folder)
	}

	for _, variable := range got.Variables {
		if !slices.Contains(
			[]string{"LOCALAPPDATA", "SYSTEMROOT", "TEMP", "TMP"},
			strings.ToUpper(variable),
		) {
			t.Errorf("the helper got the variable %s", variable)
		}
	}
}

// Safety: a sandbox that can't be set up is an error that says why, and a deleted one leaves no folder.
func TestSandboxSaysWhyItFails(t *testing.T) {
	t.Parallel()

	for _, instance := range []string{"", strings.Repeat("a", 64)} {
		_, err := proxysandbox.New(instance, "unused.exe")
		if err == nil {
			t.Errorf("%q named an AppContainer", instance)
		}
	}

	instance := name("missing")

	sandbox, err := proxysandbox.New(instance, filepath.Join(t.TempDir(), "missing.exe"))
	if err != nil || sandbox == nil {
		t.Fatal(err)

		return
	}

	_, log, err := os.Pipe()
	check(t, err)
	t.Cleanup(func() { _ = log.Close() })

	var nothing tries

	_, err = sandbox.Start(asked(t, nothing), log)
	if err == nil || !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		t.Errorf("a program that's missing: %v", err)
	}

	folder := filepath.Join(localAppData(t), "Packages", "afakt."+instance)

	_, err = os.Stat(folder)
	check(t, err)
	check(t, sandbox.Delete())

	_, err = os.Stat(folder)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the profile's folder is left: %v", err)
	}
}

// Safety: the supervisor runs without Windows folder variables, so the sandbox asks Windows for them and still gives
// the proxy a working AppContainer environment, temporary folder, and Winsock.
func TestSandboxIgnoresSupervisorEnvironment(t *testing.T) {
	local := localAppData(t)

	root, err := windows.GetWindowsDirectory()
	check(t, err)

	exe := program(t)

	for _, key := range []string{"LOCALAPPDATA", "SystemRoot", "TEMP", "TMP"} {
		t.Setenv(key, "")
		check(t, os.Unsetenv(key))
	}

	instance := name("env")

	sandbox, err := proxysandbox.New(instance, exe)
	if err != nil || sandbox == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = sandbox.Delete() })

	var nothing tries

	got := started(t, sandbox, nothing)

	profile := filepath.Join(local, "Packages", "afakt."+instance, "AC")
	temp := filepath.Join(profile, "Temp")

	for key, want := range map[string]string{
		"LOCALAPPDATA": profile,
		"SYSTEMROOT":   root,
		"TEMP":         temp,
		"TMP":          temp,
	} {
		if !strings.EqualFold(got.Environment[key], want) {
			t.Errorf("%s = %q, want %q", key, got.Environment[key], want)
		}
	}

	if !got.TempWritable {
		t.Errorf("the helper could not write to its temporary folder %q", got.Environment["TEMP"])
	}

	if got.Socket != "" {
		t.Errorf("the helper could not open a socket: %s", got.Socket)
	}
}

// unconfined is the command that runs the helper without the sandbox at path.
func unconfined(
	ctx context.Context,
	path string,
) *exec.Cmd {
	return exec.CommandContext(ctx, path)
}
