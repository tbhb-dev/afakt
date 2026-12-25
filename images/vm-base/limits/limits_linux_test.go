// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package limits_test checks the limits of a container's command in a booted
// guest, with the guest's kernel and programs. boot.sh puts this test binary
// into the guest, which runs it as root in place of the guest program.
package limits_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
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

	"github.com/containerd/containerd/v2/client"

	"go.tbhb.dev/afakt/internal/guest/launch"
)

const (
	// probeEnv makes this binary the command that the launcher starts.
	probeEnv = "AFAKT_PROBE"
	launcher = "/usr/lib/afakt/container/bin/afakt-launch"
	// The first kernel version that limits UDP.
	udpABI = 10
	// The exit status of a launcher that failed.
	launcherFailed = 125
)

// The errors.Is calls below compare errno values.
var _ error = syscall.Errno(0)

func TestMain(m *testing.M) {
	if os.Getenv(probeEnv) != "" {
		for _, step := range os.Args[1:] {
			fmt.Println(step+":", probe(step))
		}

		os.Exit(0)
	}

	os.Exit(m.Run())
}

func dial(network, address string) error {
	conn, err := new(net.Dialer).DialContext(context.Background(), network, address)
	if err != nil {
		return err //nolint:wrapcheck // The caller looks at the number alone.
	}

	return conn.Close() //nolint:wrapcheck // As above.
}

func listen(network, address string) error {
	var config net.ListenConfig

	if strings.HasPrefix(network, "udp") {
		_, err := config.ListenPacket(context.Background(), network, address)

		return err //nolint:wrapcheck // As above.
	}

	// The probe ends at once, which closes it.
	_, err := config.Listen(context.Background(), network, address)

	return err //nolint:wrapcheck // As above.
}

// sendTo sends without connecting first, from a port that the kernel picks.
func sendTo(address string) error {
	remote, err := net.ResolveUDPAddr("udp4", address)
	if err != nil {
		return err //nolint:wrapcheck // As above.
	}

	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return err //nolint:wrapcheck // As above.
	}

	_, err = conn.WriteToUDP([]byte("x"), remote)

	return errors.Join(err, conn.Close())
}

// ownSocket makes a socket and connects to it.
func ownSocket(path string) error {
	made, err := new(net.ListenConfig).Listen(context.Background(), "unix", path)
	if err != nil {
		return err //nolint:wrapcheck // As above.
	}

	return errors.Join(dial("unix", path), made.Close())
}

func network(verb, address string) error {
	switch verb {
	case "connect":
		return dial("tcp4", address)
	case "listen":
		return listen("tcp4", address)
	case "udp-connect":
		return dial("udp4", address)
	case "udp-send":
		return sendTo(address)
	case "udp-listen":
		return listen("udp4", address)
	default:
		return fmt.Errorf("%w: %s", errors.ErrUnsupported, verb)
	}
}

func attempt(verb, object string) error {
	var err error

	switch verb {
	case "read":
		_, err = os.ReadDir(object)
	case "write":
		err = os.WriteFile(object+"/probe", nil, 0o600) //nolint:gosec // The test's own path.
	case "signal":
		err = syscall.Kill(os.Getppid(), 0) // The test, outside the rules.
	case "unix":
		err = dial("unix", object)
	case "own-unix":
		err = ownSocket(object)
	default:
		err = network(verb, "127.0.0.1:"+object)
	}

	return err
}

func probe(step string) string {
	verb, object, _ := strings.Cut(step, " ")
	err := attempt(verb, object)

	switch {
	case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		return "refused"
	// Nothing listens there, and Landlock let the call through.
	case err == nil, errors.Is(err, syscall.ECONNREFUSED):
		return "allowed"
	default:
		return err.Error()
	}
}

// launched runs the launcher with a command and its limits.
func launched(t *testing.T, limits *launch.Landlock, command ...string) (int, string) {
	t.Helper()

	data, err := json.Marshal(
		launch.Request{Dir: "/", Command: command, Landlock: limits, Terminal: false},
	)
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), launcher, string(data)) //nolint:gosec // The image's.
	cmd.Env = []string{probeEnv + "=1"}

	output, err := cmd.CombinedOutput()

	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}

	return cmd.ProcessState.ExitCode(), string(output)
}

func TestVersions(t *testing.T) {
	t.Parallel()

	abi, err := launch.CheckLandlock()
	if err != nil || abi < udpABI {
		t.Errorf("Landlock ABI %d and %v, want %d or later", abi, err, udpABI)
	}

	for program, want := range map[string]string{
		"/usr/bin/runc":                          "runc version " + os.Getenv("AFAKT_RUNC") + "\n",
		"/usr/lib/afakt/container/bin/catatonit": "version " + os.Getenv("AFAKT_CATATONIT") + "_catatonit\n",
		"/usr/bin/containerd":                    " " + os.Getenv("AFAKT_CONTAINERD") + " \n",
		"/usr/bin/containerd-shim-runc-v2":       "Version:  " + os.Getenv("AFAKT_CONTAINERD") + "\n",
	} {
		//nolint:gosec // The image's programs.
		output, err := exec.CommandContext(t.Context(), program, "--version").CombinedOutput()
		if err != nil || !strings.Contains(string(output), want) {
			t.Errorf("%s: %v and %q, want %q", program, err, output, want)
		}
	}
}

// startDaemon runs the image's containerd with the image's configuration until
// ctx ends, and returns its socket. Its files are in a folder of the test.
func startDaemon(ctx context.Context, t *testing.T) string {
	t.Helper()

	folder := t.TempDir()
	socket, log := filepath.Join(folder, "containerd.sock"), filepath.Join(folder, "log")

	output, err := os.Create(log) //nolint:gosec // The test's own path.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = output.Close() }()

	//nolint:gosec // The image's program.
	daemon := exec.CommandContext(ctx, "/usr/bin/containerd", "--address", socket,
		"--root", filepath.Join(folder, "root"), "--state", filepath.Join(folder, "state"))
	daemon.Stdout, daemon.Stderr = output, output
	daemon.Cancel = func() error { return daemon.Process.Signal(syscall.SIGTERM) }
	daemon.WaitDelay = 5 * time.Second

	err = daemon.Start()
	if err != nil {
		t.Fatal(err)
	}

	ended := make(chan struct{})

	go func() { _ = daemon.Wait(); close(ended) }()

	// The test's context has ended by then, which ends the daemon.
	t.Cleanup(func() {
		<-ended

		if t.Failed() {
			data, err := os.ReadFile(log) //nolint:gosec // The test's own path.
			t.Logf("containerd's output, %v:\n%s", err, data)
		}
	})

	for {
		_, err = os.Stat(socket)
		if err == nil {
			return socket
		}

		select {
		case <-ended:
			t.Fatalf("containerd ended early: %v", daemon.ProcessState)
		case <-ctx.Done():
			t.Fatal("containerd made no socket in time")
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// listening tells whether anything in the guest listens on a TCP port.
func listening(t *testing.T) bool {
	t.Helper()

	for _, table := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		data, err := os.ReadFile(table) //nolint:gosec // The kernel's.
		if err != nil {
			t.Fatal(err)
		}

		// The fourth field is the state, and 0A is LISTEN.
		for line := range strings.Lines(string(data)) {
			fields := strings.Fields(line)
			if len(fields) > 3 && fields[3] == "0A" {
				return true
			}
		}
	}

	return false
}

// The daemon has what it needs to run containers, and none of the plugins for
// Kubernetes, for fetching images or for the Node Resource Interface.
func TestPlugins(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	daemon, err := client.New(startDaemon(ctx, t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = daemon.Close() }()

	answer, err := daemon.IntrospectionService().Plugins(ctx)
	if err != nil {
		t.Fatal(err)
	}

	failures := make(map[string]string)
	for _, plugin := range answer.GetPlugins() {
		failures[plugin.GetType()+"."+plugin.GetID()] = plugin.GetInitErr().GetMessage()
	}

	for _, name := range []string{
		"io.containerd.runtime.v2.task",
		"io.containerd.grpc.v1.tasks",
		"io.containerd.grpc.v1.containers",
	} {
		failure, found := failures[name]
		if !found || failure != "" {
			t.Errorf("%s: loaded %t, error %q", name, found, failure)
		}
	}

	for _, name := range []string{
		"io.containerd.grpc.v1.cri",
		"io.containerd.cri.v1.images",
		"io.containerd.cri.v1.runtime",
		"io.containerd.grpc.v1.transfer",
		"io.containerd.transfer.v1.local",
		"io.containerd.nri.v1.nri",
	} {
		if _, found := failures[name]; found {
			t.Errorf("the daemon has %s", name)
		}
	}

	// The probes of TestLimits listen for a moment. The daemon's would stay.
	waitFor(t, "have no TCP listener", func() bool { return !listening(t) })
}

// children lists the processes whose parent is pid.
func children(t *testing.T, pid int) []string {
	t.Helper()

	entries, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatal(err)
	}

	var found []string

	for _, entry := range entries {
		status, err := os.ReadFile("/proc/" + entry.Name() + "/status")
		if err == nil && strings.Contains(string(status), "\nPPid:\t"+strconv.Itoa(pid)+"\n") {
			found = append(found, entry.Name())
		}
	}

	return found
}

// waitFor polls until done holds, for a few seconds.
func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()

	for range 100 {
		if done() {
			return
		}

		time.Sleep(50 * time.Millisecond)
	}

	t.Fatal("timed out: " + what)
}

// catatonit holds a container without a command, as its process 1.
func TestCatatonit(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	pause := exec.CommandContext(ctx, "/usr/lib/afakt/container/bin/catatonit", "-P")
	pause.SysProcAttr = new(syscall.SysProcAttr)
	pause.SysProcAttr.Cloneflags = syscall.CLONE_NEWPID

	err := pause.Start()
	if err != nil {
		t.Fatal(err)
	}

	// The shell ends at once, which leaves sleep without a parent.
	namespace := strconv.Itoa(pause.Process.Pid)
	//nolint:gosec // The test's own process.
	orphan := exec.CommandContext(ctx, "/bin/busybox", "nsenter", "-t", namespace, "-p",
		"/bin/sh", "-c", "sleep 1 >/dev/null 2>&1 &")

	output, err := orphan.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, output)
	}

	var adopted []string

	waitFor(t, "adopt the orphan", func() bool {
		adopted = children(t, pause.Process.Pid)

		return len(adopted) == 1
	})
	// A process that nobody collects stays in /proc.
	waitFor(t, "collect the orphan", func() bool {
		_, err := os.Stat("/proc/" + adopted[0])

		return errors.Is(err, os.ErrNotExist)
	})

	err = pause.Process.Signal(syscall.SIGTERM)
	if err != nil {
		t.Fatal(err)
	}

	err = pause.Wait()
	if err != nil || ctx.Err() != nil {
		t.Errorf("catatonit after TERM: %v, %v", err, ctx.Err())
	}
}

func TestLimits(t *testing.T) {
	t.Parallel()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	// Sockets that the command didn't make: beside those of the guest's services,
	// in a folder that it may write, and without a file.
	const guest, theirs, abstract = "/run/guest.sock", "/tmp/theirs.sock", "@afakt-theirs"

	for _, address := range []string{guest, theirs, abstract} {
		listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", address)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = listener.Close() })
	}

	for _, folder := range []string{"/var/log", "/.afakt/info", "/.afakt/private", "/root/home"} {
		err = os.MkdirAll(folder, 0o700)
		if err != nil {
			t.Fatal(err)
		}
	}

	// The steps with what both rules make of them. Without rules, all pass.
	both := []string{
		"write /tmp: allowed",
		"write /root/home: allowed",
		"read /usr: allowed",
		"read /.afakt/info: allowed",
		"read /.afakt/private: refused",
		"signal parent: refused",
		"connect 443: allowed",
		"connect 1234: refused",
		"connect 15001: refused",
		"listen 0: allowed",
		"listen 9229: allowed",
		"listen 6006: refused",
		"udp-connect 53: allowed",
		"udp-connect 1234: refused",
		"udp-send 53: allowed",
		"udp-send 1234: refused",
		"udp-listen 0: allowed",
		"udp-listen 5353: refused",
		"unix " + guest + ": refused",
		"unix " + theirs + ": refused",
		"unix " + abstract + ": refused",
	}
	// The workspace disk and the logs are outside the narrow rules only.
	narrow := append(slices.Clone(both), "read /work: refused", "read /var/log: refused",
		"write /work/workspace: refused", "own-unix /tmp/narrow.sock: allowed")
	wide := append(slices.Clone(both), "read /work: allowed", "read /var/log: allowed",
		"write /work/workspace: allowed", "own-unix /tmp/wide.sock: allowed")
	allowed := strings.ReplaceAll(strings.Join(narrow, "\n"), ": refused", ": allowed")

	// The cases share sockets and ports, so they run one after another.
	limited(t, self, "", strings.Split(allowed, "\n"))
	limited(t, self, launch.RulesLaunch, narrow)
	limited(t, self, launch.RulesWide, wide)
	linkedTemp(t)
}

// limited runs the steps of want as one command, under rules if it names any.
func limited(t *testing.T, self, rules string, want []string) {
	t.Helper()

	command := append(make([]string, 0, len(want)+1), self)

	for _, line := range want {
		step, _, _ := strings.Cut(line, ":")
		command = append(command, step)
	}

	var limits *launch.Landlock
	if rules != "" {
		limits = new(launch.Landlock)
		limits.Rules, limits.Home = rules, "/root/home"
	}

	code, output := launched(t, limits, command...)
	if lines := strings.Join(want, "\n") + "\n"; code != 0 || output != lines {
		t.Errorf("rules %q: exit status %d and\n%s\nwant\n%s", rules, code, output, lines)
	}
}

// Root in a container can put a link to /etc where /var/tmp was. It runs after
// the other cases, because it changes what they see.
func linkedTemp(t *testing.T) {
	t.Helper()

	err := errors.Join(os.RemoveAll("/var/tmp"), os.Symlink("/etc", "/var/tmp"))
	if err != nil {
		t.Fatal(err)
	}

	for _, rules := range []string{launch.RulesLaunch, launch.RulesWide} {
		limits := new(launch.Landlock)
		limits.Rules = rules

		code, output := launched(t, limits, "/bin/true")
		if code != launcherFailed || !strings.Contains(output, "is a link: /var/tmp") {
			t.Errorf("rules %q: status %d and %q, want %d", rules, code, output, launcherFailed)
		}
	}
}
