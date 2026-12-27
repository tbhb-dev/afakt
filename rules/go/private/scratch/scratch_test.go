// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package scratch_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/rules/go/private/scratch"
)

// The test binary doubles as the process that TestCommandStops runs, and as
// the one which that process starts.
const (
	addressEnv = "FAKE_STOP_ADDRESS"
	roleEnv    = "FAKE_STOP_ROLE"
)

// patience is how long a test waits for another process.
const patience = 10 * time.Second

func TestMain(m *testing.M) {
	if address := os.Getenv(addressEnv); address != "" {
		os.Exit(stayConnected(address, os.Getenv(roleEnv)))
	}

	os.Exit(m.Run())
}

// stayConnected connects to address, says its role and waits for the
// connection to end. The child first starts a grandchild with its own output.
func stayConnected(address, role string) int {
	var dialer net.Dialer

	conn, err := dialer.DialContext(context.Background(), "tcp", address)
	if err != nil {
		return 1
	}

	if role == "child" {
		//nolint:gosec // The test binary starts itself.
		cmd := exec.CommandContext(context.Background(), os.Args[0])

		cmd.Env = append(os.Environ(), roleEnv+"=grandchild")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr

		if cmd.Start() != nil {
			return 1
		}
	}

	_, _ = fmt.Fprintln(conn, role)
	_, _ = io.Copy(io.Discard, conn)

	return 0
}

// accept takes the connections of the child and the grandchild, by role. They
// are closed with the test, which ends a process that is still connected.
func accept(t *testing.T, listener net.Listener) map[string]net.Conn {
	t.Helper()

	// A process that never connects ends the wait.
	time.AfterFunc(patience, func() { _ = listener.Close() })

	conns := map[string]net.Conn{}

	for range 2 {
		conn, err := listener.Accept()
		if err != nil {
			t.Fatalf("after %d connections: %v", len(conns), err)
		}

		t.Cleanup(func() { _ = conn.Close() })

		_ = conn.SetReadDeadline(time.Now().Add(patience))

		role, err := bufio.NewReader(conn).ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}

		conns[strings.TrimSpace(role)] = conn
	}

	return conns
}

// TestCommandStops ends the context of a command whose process has started
// another with the same output. It waits in real time: two processes, their
// pipe and their sockets are what it tests, and they have no clock to inject.
func TestCommandStops(t *testing.T) {
	// With it, rules_go runs the child in a second process, and the stop
	// would reach only the first. Setenv first restores it afterward.
	t.Setenv("XML_OUTPUT_FILE", "")

	_ = os.Unsetenv("XML_OUTPUT_FILE")

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var out bytes.Buffer

	env := append(os.Environ(), addressEnv+"="+listener.Addr().String(), roleEnv+"=child")

	cmd := scratch.Command(ctx, os.Args[0], nil, t.TempDir(), env, &out)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	child := accept(t, listener)["child"]

	cancel()
	requireStops(t, cmd)

	// The end of the connection, or on Windows its reset: the child is gone.
	_, err = child.Read(make([]byte, 1))
	if err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("the child still runs: %v", err)
	}
}

// requireStops waits for cmd, whose context has ended.
func requireStops(t *testing.T, cmd *exec.Cmd) {
	t.Helper()

	waited := make(chan error, 1)

	go func() { waited <- cmd.Wait() }()

	select {
	case err := <-waited:
		if err == nil {
			t.Error("a stopped command succeeded")
		}
	case <-time.After(patience):
		t.Fatalf("the command has not returned %v after its context ended", patience)
	}
}

//nolint:paralleltest // It sends a signal to the whole test process.
func TestUntilStopped(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Go doesn't implement sending os.Interrupt on Windows")
	}

	const ended = 3

	status := scratch.UntilStopped(func(ctx context.Context) int {
		self, _ := os.FindProcess(os.Getpid())
		if err := self.Signal(os.Interrupt); err != nil {
			t.Error(err)
		}

		select {
		case <-ctx.Done():
			return ended
		case <-time.After(patience):
			t.Error("an interrupt didn't end the context")

			return 1
		}
	})
	if status != ended {
		t.Errorf("status %d, want the one that run returns", status)
	}
}

func write(t *testing.T, dir, name, content string) string {
	t.Helper()

	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return p
}

func TestReadManifest(t *testing.T) {
	t.Parallel()

	name := write(t, t.TempDir(), "manifest", "mut\tbazel-out/a.go\tp/a.go\ndep\tq.go\tq/q.go\n")

	got, err := scratch.ReadManifest(name)
	if err != nil {
		t.Fatal(err)
	}

	want := []scratch.Entry{
		{Role: scratch.RoleMut, Src: "bazel-out/a.go", Rel: "p/a.go"},
		{Role: scratch.RoleDep, Src: "q.go", Rel: "q/q.go"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestReadManifestRejects(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if _, err := scratch.ReadManifest(filepath.Join(dir, "missing")); err == nil {
		t.Error("a missing manifest was read")
	}

	if _, err := scratch.ReadManifest(write(t, dir, "bad", "mut\tonly-two\n")); err == nil {
		t.Error("a line of two fields was read")
	}
}

func TestNewCopiesTheModuleAndIsolatesGo(t *testing.T) {
	t.Parallel()

	src := t.TempDir()
	entries := []scratch.Entry{
		{Role: scratch.RoleMod, Src: write(t, src, "go.mod", "module m\n"), Rel: "go.mod"},
		{Role: scratch.RoleMut, Src: write(t, src, "a.go", "package p\n"), Rel: "p/a.go"},
	}

	w, err := scratch.New("scratch-test-", entries, filepath.Join("sdk", "bin", "go"), "")
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(w.Mod, "p", "a.go"))
	if err != nil || string(got) != "package p\n" {
		t.Errorf("p/a.go is %q, %v", got, err)
	}

	for _, sub := range []string{"home", "tmp"} {
		if st, err := os.Stat(filepath.Join(w.Dir, sub)); err != nil || !st.IsDir() {
			t.Errorf("%s is missing: %v", sub, err)
		}
	}

	if !strings.Contains(strings.Join(w.Env, "\n"), "GOPROXY=off") {
		t.Errorf("modules are not offline: %v", w.Env)
	}

	w.Close()

	if _, err := os.Stat(w.Dir); !os.IsNotExist(err) {
		t.Errorf("Close left %s: %v", w.Dir, err)
	}
}

func TestNewPointsReplaceAtSiblings(t *testing.T) {
	t.Parallel()

	src := t.TempDir()
	entries := []scratch.Entry{
		{
			Role: scratch.RoleMod,
			Src:  write(t, src, "go.mod", "module m\n\nreplace s => ../s\n"),
			Rel:  "go.mod",
		},
		{Role: scratch.RoleMod, Src: write(t, src, "s.mod", "module s\n"), Rel: "../s/go.mod"},
	}

	w, err := scratch.New("scratch-test-", entries, "go", "")
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	got, err := os.ReadFile(filepath.Join(w.Mod, "go.mod"))

	want := "module m\n\nreplace s => " + filepath.ToSlash(w.Dir) + "/s\n"
	if err != nil || string(got) != want {
		t.Errorf("go.mod is %q, %v; want %q", got, err, want)
	}

	if _, err := os.Stat(filepath.Join(w.Dir, "s", "go.mod")); err != nil {
		t.Errorf("the sibling is not next to the module: %v", err)
	}
}

func TestNewKeepsGoModWithoutSiblings(t *testing.T) {
	t.Parallel()

	src := t.TempDir()
	mod := "module m\n\nreplace s => ../s\n"

	w, err := scratch.New(
		"scratch-test-",
		[]scratch.Entry{{Role: scratch.RoleMod, Src: write(t, src, "go.mod", mod), Rel: "go.mod"}},
		"go",
		"",
	)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if got, err := os.ReadFile(filepath.Join(w.Mod, "go.mod")); err != nil || string(got) != mod {
		t.Errorf("go.mod is %q, %v; want it unchanged", got, err)
	}
}

func TestNewRejectsAMissingSource(t *testing.T) {
	t.Parallel()

	entries := []scratch.Entry{
		{Role: scratch.RoleMod, Src: filepath.Join(t.TempDir(), "absent"), Rel: "go.mod"},
	}
	if _, err := scratch.New("scratch-test-", entries, "go", ""); err == nil {
		t.Error("a missing source was copied")
	}
}

func TestCommandCollectsOutput(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	cmd := scratch.Command(t.Context(), "go", []string{"version"}, t.TempDir(), os.Environ(), &out)
	if err := cmd.Run(); err != nil {
		t.Skipf("no go command to run: %v", err)
	}

	if !strings.HasPrefix(out.String(), "go version") {
		t.Errorf("output is %q", out.String())
	}
}

func TestEnviron(t *testing.T) {
	t.Parallel()

	env := scratch.Environ(
		[]string{"PATH=/usr/bin", "GOFLAGS=-mod=vendor", "CGO_ENABLED=1", "LANG=C"},
		filepath.Join("sdk", "bin", "go"),
		"w",
		"",
	)
	got := map[string]string{}

	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if _, dup := got[k]; dup {
			t.Errorf("%s set twice", k)
		}

		got[k] = v
	}

	for k, want := range map[string]string{
		"PATH":        filepath.Join("sdk", "bin") + string(os.PathListSeparator) + "/usr/bin",
		"GOROOT":      "sdk",
		"GOFLAGS":     "-modcacherw",
		"GOPROXY":     "off",
		"CGO_ENABLED": "0",
		"LANG":        "C",
	} {
		if got[k] != want {
			t.Errorf("%s=%q, want %q", k, got[k], want)
		}
	}

	if scratch.PathOf(env) != got["PATH"] {
		t.Errorf("PathOf is %q", scratch.PathOf(env))
	}

	if scratch.FileURL("/p/proxy") != "file:///p/proxy" {
		t.Error(scratch.FileURL("/p/proxy"))
	}

	if !strings.HasPrefix(scratch.FileURL(`C:\p\proxy`), "file:///") {
		t.Error(scratch.FileURL(`C:\p\proxy`))
	}
}
