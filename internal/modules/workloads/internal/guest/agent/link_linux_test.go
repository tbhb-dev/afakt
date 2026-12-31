// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent_test

import (
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/opencontainers/runtime-spec/specs-go"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/guesttest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/entrypoint"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/agent"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/capture"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/dns"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/runtime"
)

// model is the internal name that the host gives a model.
const model = "llm.afakt.internal"

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// machine is a guest that has signed in, and its host. It's also a made-up
// containerd with real processes, and the one container there.
type machine struct {
	client.Container

	cleanup func(func())
	folder  string // everything of the guest
	script  string // what the next process runs, in a shell
	created func() // runs when containerd makes the container
	started func() // runs before containerd answers that a process has started
	asked   func() // runs when the guest then asks for its number
}

// shell is one of its processes.
type shell struct {
	client.Task
	*exec.Cmd

	machine *machine
	pipes   cio.IO
	exited  chan client.ExitStatus // for each of its two waiters
}

//nolint:ireturn // The client's interface.
func (m *machine) NewContainer(
	context.Context, string, ...client.NewContainerOpts,
) (client.Container, error) {
	m.created()

	return m, nil
}

func (m *machine) Spec(context.Context) (*specs.Spec, error) {
	//nolint:exhaustruct_v5 // What a command needs.
	return &specs.Spec{Process: new(specs.Process), Root: &specs.Root{Path: m.folder}}, nil
}

//nolint:ireturn // The client's interface.
func (m *machine) NewTask(
	ctx context.Context, create cio.Creator, _ ...client.NewTaskOpts,
) (client.Task, error) {
	pipes, err := create("")
	//nolint:gosec // The test's own script. Its arguments follow at the start.
	child := exec.CommandContext(ctx, "/bin/sh", "-c", "exec >$0 2>$1 <${2:-/dev/null}; "+m.script)
	child.Dir = m.folder
	// As runc does. A signal to its process group then never reaches the test.
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true} //nolint:exhaustruct_v5 // Only this.

	return &shell{nil, child, m, pipes, make(chan client.ExitStatus, 2)}, err
}

//nolint:ireturn // The client's interface.
func (s *shell) Exec(
	ctx context.Context, _ string, described *specs.Process, create cio.Creator,
) (client.Process, error) {
	var request entrypoint.Request

	err := json.Unmarshal([]byte(described.Args[1]), &request)
	if err != nil {
		return nil, fmt.Errorf("read the request: %w", err)
	}

	// A command is a shell script, or a program with its arguments.
	command := *s.machine
	command.script = "exec " + strings.Join(request.Command, " ")

	if request.Command[0] == "/bin/sh" {
		command.script = request.Command[2]
	}

	return command.NewTask(ctx, create)
}

func (s *shell) Start(context.Context) error {
	pipes := s.pipes.Config()
	pipes.Stdout = cmp.Or(pipes.Stdout, os.DevNull)
	pipes.Stderr = cmp.Or(pipes.Stderr, os.DevNull)
	s.Args = append(s.Args, pipes.Stdout, pipes.Stderr, pipes.Stdin)

	err := s.Cmd.Start()
	if err != nil {
		return fmt.Errorf("start the program: %w", err)
	}

	s.machine.cleanup(func() { _ = s.Process.Kill() })

	go func() {
		_ = s.Cmd.Wait()

		code := s.ProcessState.ExitCode()
		if status, ok := s.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			code = 128 + int(status.Signal())
		}

		for range cap(s.exited) {
			s.exited <- *client.NewExitStatus(uint32(code&255), time.Time{}, nil)
		}
	}()

	s.machine.started()

	return nil
}

func (s *shell) Wait(context.Context) (<-chan client.ExitStatus, error) { return s.exited, nil }

// Kill signals the process alone, so what it started runs on. If the process has
// ended already, containerd's client has an error that the guest takes for success.
func (s *shell) Kill(_ context.Context, signal syscall.Signal, _ ...client.KillOpts) error {
	_ = s.Process.Signal(signal)

	return nil
}

// Delete waits for the output, as containerd's shim does for up to 10 seconds.
func (s *shell) Delete(context.Context, ...client.ProcessDeleteOpts) (*client.ExitStatus, error) {
	s.pipes.Wait()

	return nil, s.pipes.Close() //nolint:wrapcheck // Nothing reads it.
}

func (*shell) CloseIO(context.Context, ...client.IOCloserOpts) error { return nil }

//nolint:ireturn // The client's interface.
func (s *shell) IO() cio.IO { return s.pipes }

// Pid is 0 for a process that didn't start, as in containerd's client.
func (s *shell) Pid() uint32 {
	if s.Process == nil {
		return 0
	}

	s.machine.asked()

	return uint32(s.Process.Pid) //nolint:gosec // It fits.
}

// oneName is the name that every address of the program's side has.
type oneName string

func (n oneName) Name(netip.Addr) (string, bool) { return string(n), true }

// issued makes one end's certificate and key.
func issued(t *testing.T, usage x509.ExtKeyUsage, names ...string) ([]byte, *ecdsa.PrivateKey) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil || key == nil {
		t.Fatal(err)

		return nil, nil
	}

	var template x509.Certificate

	template.SerialNumber, template.DNSNames = big.NewInt(1), names
	template.ExtKeyUsage = []x509.ExtKeyUsage{usage}
	template.NotAfter = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	return der, key
}

// bootFiles writes the guest's boot files into folder, and returns the host's end of them.
func bootFiles(t *testing.T, folder string) (tls.Certificate, []byte) {
	t.Helper()

	host, hostKey := issued(t, x509.ExtKeyUsageServerAuth, "host.test")
	guest, guestKey := issued(t, x509.ExtKeyUsageClientAuth)

	encoded, err := x509.MarshalPKCS8PrivateKey(guestKey)
	if err != nil {
		t.Fatal(err)
	}

	for name, data := range map[string][]byte{
		"host.der":   host,
		"client.pem": pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: guest}),
		"client.key": pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Headers: nil, Bytes: encoded}),
	} {
		err := os.WriteFile(filepath.Join(folder, name), data, 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	var identity tls.Certificate

	identity.Certificate, identity.PrivateKey = [][]byte{host}, hostKey

	return identity, guest
}

// rootfs is an image with the files that a container's spec needs.
func rootfs(t *testing.T) string {
	t.Helper()

	root := t.TempDir()

	err := errors.Join(os.Mkdir(root+"/etc", 0o700),
		os.WriteFile(root+"/etc/passwd", []byte("run:x:1000:1000::/home/run:/bin/sh\n"), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	return root
}

// guestEnd is a running guest, and what the test has of its ends.
type guestEnd struct {
	host     tls.Certificate
	guestDER []byte
	conn     net.Conn
	ran      chan error
	folder   string
	saved    chan time.Duration
	programs chan string // where the guest captures connections
	names    chan []string
	asks     chan dns.Ask // what answers the names that the guest doesn't know
}

// shortPath is a socket's path in a new folder. The system limits its length, which a test's own folder can pass.
func shortPath() (string, error) {
	folder, err := os.MkdirTemp("/tmp", "link")
	if err != nil {
		return "", fmt.Errorf("a short folder: %w", err)
	}

	return filepath.Join(folder, "s"), nil
}

// listen opens a Unix socket, whose path has a limit that a test's own folder can pass.
func listen(t *testing.T) net.Listener {
	t.Helper()

	socket, err := shortPath()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(socket)) })

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "unix", socket)
	if err != nil || listener == nil {
		t.Fatal(err)

		return nil
	}

	t.Cleanup(func() { _ = listener.Close() })

	return listener
}

// run is the guest program, which dials the host at address.
func (g *guestEnd) run(t *testing.T, address string) {
	t.Helper()

	runs := new(machine)
	runs.cleanup, runs.folder, runs.script = t.Cleanup, g.folder, "exec sleep 600"
	runs.created, runs.started, runs.asked = func() {}, func() {}, func() {}
	workload := &runtime.Workload{
		Daemon: runs, Root: rootfs(t), Logs: t.TempDir(), Workspace: t.TempDir(),
		Prepare: func(string) error { return nil },
	}
	config := agent.Config{
		Folder: g.folder, Workload: workload, Scratch: t.TempDir(),
		SetClock: func(time.Time) error { return nil },
		Save: func(grace time.Duration) error {
			g.saved <- grace

			return nil
		},
		Dial: func(ctx context.Context) (net.Conn, error) {
			var dialer net.Dialer

			return dialer.DialContext(ctx, "unix", address)
		},
		Network: g.network,
	}

	go func() { g.ran <- agent.Run(t.Context(), config) }()
}

// startGuest runs the guest and accepts its connection over a Unix socket.
func startGuest(t *testing.T) *guestEnd {
	t.Helper()

	folder := t.TempDir()
	host, guestDER := bootFiles(t, folder)
	listener := listen(t)
	end := &guestEnd{
		host: host, guestDER: guestDER, conn: nil, ran: make(chan error, 1),
		folder: folder, saved: make(chan time.Duration, 1),
		asks:     make(chan dns.Ask, 1),
		programs: make(chan string, 1), names: make(chan []string, 1),
	}

	if listener == nil {
		return end
	}

	end.run(t, listener.Addr().String())

	accepted, err := listener.Accept()
	if err != nil || accepted == nil {
		t.Fatal(err)

		return end
	}

	t.Cleanup(func() { _ = accepted.Close() })

	end.conn = accepted

	return end
}

// network captures the connections to a local port, which stands for the guest's interception.
func (g *guestEnd) network(
	ctx context.Context, names []string, ask dns.Ask, dial capture.DialFunc,
) error {
	var config net.ListenConfig

	listener, err := config.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	go capture.Serve(ctx, listener, oneName(model), dial)

	g.names <- names

	g.asks <- ask

	g.programs <- listener.Addr().String()

	return nil
}

// waitForShutdown checks that the guest saved the disks and shut down.
func (g *guestEnd) waitForShutdown(t *testing.T) {
	t.Helper()

	select {
	case err := <-g.ran:
		if err != nil {
			t.Errorf("want a clean end, got %v", err)
		}
	case <-time.After(time.Minute):
		t.Fatal("the guest didn't end")
	}

	<-g.saved
}

// dialProgram is a program in the guest that connects to address.
func dialProgram(t *testing.T, address string) *net.TCPConn {
	t.Helper()

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), "tcp", address)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	program, ok := conn.(*net.TCPConn)
	if !ok {
		t.Fatal("not TCP")
	}

	return program
}

// gone checks that the boot files aren't on a disk anymore.
func gone(t *testing.T, folder string) {
	t.Helper()

	for _, name := range []string{"host.der", "client.pem", "client.key"} {
		_, err := os.Stat(filepath.Join(folder, name))
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still exists: %v", name, err)
		}
	}
}

// The whole of an ordinary use of the guest, over a local socket: the host drives it through guestclient.
func TestTheHostDrivesTheGuest(t *testing.T) {
	t.Parallel()

	guest := startGuest(t)
	if guest.conn == nil {
		t.Fatal("no guest connection")
	}

	guesttest.Drive(t, guest.conn, guest.host, guest.guestDER, model, func() string {
		names := <-guest.names
		if !slices.Equal(names, []string{model}) {
			t.Errorf("the network got %q", names)
		}

		return <-guest.programs
	}, dialProgram, func(query []byte) ([]byte, error) {
		ask := <-guest.asks
		guest.asks <- ask

		return ask(t.Context(), query)
	})
	gone(t, guest.folder)
	guest.waitForShutdown(t)
}
