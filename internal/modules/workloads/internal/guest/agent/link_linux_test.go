// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net"
	"net/netip"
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
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/agent"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/capture"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/launch"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/runtime"
)

// model is the internal name that the host gives a model.
const model = "llm.afakt.internal"

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// daemon is a made-up containerd that runs each command as a program of its own, in a session of its own, so that
// a signal to its process group never reaches the test.
type daemon struct {
	// command makes the program that runs script, and ends with the test.
	command func(script string) *exec.Cmd
}

type box struct {
	client.Container

	daemon *daemon
	spec   []byte
}

//nolint:ireturn // The fake daemon answers as the client of containerd.
func (d *daemon) NewContainer(
	ctx context.Context, _ string, opts ...client.NewContainerOpts,
) (client.Container, error) {
	var meta containers.Container

	for _, opt := range opts {
		err := opt(namespaces.WithNamespace(ctx, "default"), nil, &meta)
		if err != nil {
			return nil, err
		}
	}

	return &box{Container: nil, daemon: d, spec: meta.Spec.GetValue()}, nil
}

func (b *box) Spec(context.Context) (*oci.Spec, error) {
	spec := new(oci.Spec)

	err := json.Unmarshal(b.spec, spec)
	if err != nil {
		return nil, fmt.Errorf("read the spec: %w", err)
	}

	return spec, nil
}

// NewTask makes process 1, which catatonit would be.
//
//nolint:ireturn // The fake container makes process 1 as containerd does.
func (b *box) NewTask(
	_ context.Context, create cio.Creator, _ ...client.NewTaskOpts,
) (client.Task, error) {
	pipes, err := create("main")
	if err != nil {
		return nil, err
	}

	return newProcess(b.daemon, pipes, "sleep 600"), nil
}

type process struct {
	client.Task

	daemon *daemon
	pipes  cio.IO
	script string
	held   *os.File
	pid    uint32
	code   uint32
	exited chan struct{}
}

func newProcess(owner *daemon, pipes cio.IO, script string) *process {
	return &process{
		Task: nil, daemon: owner, pipes: pipes, script: script, held: nil, pid: 0, code: 0,
		exited: make(chan struct{}),
	}
}

//nolint:ireturn // The fake process starts commands through the same interface.
func (p *process) Exec(
	_ context.Context, name string, described *specs.Process, create cio.Creator,
) (client.Process, error) {
	var request launch.Request

	pipes, err := create(name)
	if err != nil {
		return nil, err
	}

	err = json.Unmarshal([]byte(described.Args[1]), &request)
	if err != nil {
		return nil, fmt.Errorf("read the request: %w", err)
	}

	// A command is a shell script, or a program with its arguments.
	script := strings.Join(request.Command, " ")
	if request.Command[0] == "/bin/sh" {
		script = request.Command[2]
	}

	return newProcess(p.daemon, pipes, script), nil
}

func (p *process) Start(context.Context) error {
	child := p.daemon.command(p.script)
	attributes := new(syscall.SysProcAttr)
	attributes.Setsid = true
	child.SysProcAttr = attributes
	opened := p.streams(child)

	err := child.Start()
	if err != nil {
		return fmt.Errorf("start the program: %w", err)
	}

	pid := child.Process.Pid
	if pid > 0 && pid <= math.MaxInt32 {
		p.pid = uint32(pid)
	}

	go p.reap(child, opened)

	return nil
}

func (p *process) Wait(ctx context.Context) (<-chan client.ExitStatus, error) {
	statuses := make(chan client.ExitStatus, 1)

	go func() {
		select {
		case <-ctx.Done():
			statuses <- *client.NewExitStatus(client.UnknownExitStatus, time.Time{}, ctx.Err())
		case <-p.exited:
			statuses <- *client.NewExitStatus(p.code, time.Time{}, nil)
		}
	}()

	return statuses, nil
}

func (p *process) Pid() uint32 { return p.pid }

//nolint:ireturn // The runtime reads the pipes through the interface of containerd.
func (p *process) IO() cio.IO { return p.pipes }

func (p *process) CloseIO(context.Context, ...client.IOCloserOpts) error {
	err := p.held.Close()
	if err != nil {
		return fmt.Errorf("close the input: %w", err)
	}

	return nil
}

func (p *process) Delete(context.Context, ...client.ProcessDeleteOpts) (*client.ExitStatus, error) {
	_ = p.held.Close()
	p.pipes.Cancel()

	err := p.pipes.Close()
	if err != nil {
		return nil, fmt.Errorf("close the pipes: %w", err)
	}

	return client.NewExitStatus(p.code, time.Time{}, nil), nil
}

// streams opens the program's ends of its pipes, and returns what to close once it has ended.
func (p *process) streams(child *exec.Cmd) []*os.File {
	config := p.pipes.Config()
	if config.Stdout == "" {
		return nil
	}

	out, _ := os.OpenFile(config.Stdout, os.O_WRONLY, 0)
	errs, _ := os.OpenFile(config.Stderr, os.O_WRONLY, 0)
	child.Stdout, child.Stderr = out, errs

	if config.Stdin == "" {
		return []*os.File{out, errs}
	}

	p.held, _ = os.OpenFile(config.Stdin, os.O_RDWR, 0)
	input, _ := os.Open(config.Stdin)
	child.Stdin = input

	return []*os.File{out, errs, input}
}

func (p *process) reap(child *exec.Cmd, opened []*os.File) {
	_ = child.Wait()

	for _, file := range opened {
		_ = file.Close()
	}

	code := child.ProcessState.ExitCode()

	status, ok := child.ProcessState.Sys().(syscall.WaitStatus)
	if ok && status.Signaled() {
		code = 128 + int(status.Signal())
	}

	if code >= 0 && code <= math.MaxUint8 {
		p.code = uint32(code)
	}

	close(p.exited)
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
func bootFiles(t *testing.T, folder string) guestclient.Identity {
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

	var identity guestclient.Identity

	identity.Certificate.Certificate, identity.Certificate.PrivateKey = [][]byte{host}, hostKey
	identity.Guest = guest

	return identity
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
	session  *guestclient.Session
	ran      chan error
	folder   string
	saved    chan time.Duration
	programs chan string // where the guest captures connections
	names    chan []string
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

	ctx := t.Context()
	runs := &daemon{command: func(script string) *exec.Cmd {
		// The script comes in the environment, so that the command line stays fixed.
		child := exec.CommandContext(ctx, "/bin/sh", "-c", `eval "$SCRIPT"`)
		child.Env = []string{"SCRIPT=" + script, "PATH=/usr/bin:/bin"}

		return child
	}}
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

// startGuest runs the guest, which dials the host over a Unix socket, and signs it in.
func startGuest(t *testing.T) *guestEnd {
	t.Helper()

	folder := t.TempDir()
	identity := bootFiles(t, folder)
	listener := listen(t)
	end := &guestEnd{
		session: nil, ran: make(chan error, 1), folder: folder, saved: make(chan time.Duration, 1),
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

	session, err := guestclient.Connect(t.Context(), accepted, identity)
	if err != nil || session == nil {
		t.Fatal(err)

		return end
	}

	t.Cleanup(func() { _ = session.Close() })

	end.session = session

	return end
}

// network captures the connections to a local port, which stands for the guest's interception.
func (g *guestEnd) network(ctx context.Context, names []string, dial capture.DialFunc) error {
	var config net.ListenConfig

	listener, err := config.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	go capture.Serve(ctx, listener, oneName(model), dial)

	g.names <- names

	g.programs <- listener.Addr().String()

	return nil
}

// makeContainer creates and starts a container that's held open for commands.
func makeContainer(t *testing.T, session *guestclient.Session) {
	t.Helper()

	names := []string{model}
	rules := guestclient.TaskSecurity{Landlock: guestclient.LandlockRulesNone}

	created, err := session.CreateContainerWithResponse(t.Context(), guestclient.ContainerCreate{
		Name:          "main",
		Disk:          "image",
		Digest:        "sha256:" + strings.Repeat("a", 64),
		User:          "0",
		Hold:          true,
		Names:         &names,
		Security:      guestclient.Security{Exec: rules, Main: nil},
		Args:          nil,
		CaCertificate: nil,
		Env:           nil,
		ImageEnv:      nil,
		Stdin:         false,
		Tty:           false,
		WorkingDir:    nil,
	})
	if err != nil || created == nil || created.JSON200 == nil {
		t.Fatal(err)
	}

	started, err := session.StartContainerWithResponse(
		t.Context(),
		"main",
		guestclient.ContainerStart{
			TaskId: nil, TtySize: nil,
		},
	)
	if err != nil || started == nil || started.JSON200 == nil || !started.JSON200.Started {
		t.Fatal(err)
	}
}

func execute(t *testing.T, session *guestclient.Session, commandID string, args ...string) {
	t.Helper()

	answer, err := session.ExecWithResponse(t.Context(), guestclient.Exec{
		Id: commandID, Command: guestclient.Command{Args: args, Dir: nil, Env: nil},
		Container: nil, Tty: nil, TtySize: nil,
	})
	if err != nil || answer == nil || answer.JSON200 == nil || !answer.JSON200.Started {
		t.Fatal(err)
	}
}

// output reads a command's output to its end, and its exit status.
func output(t *testing.T, session *guestclient.Session, commandID string) (string, int) {
	t.Helper()

	stream, err := session.Output(t.Context(), commandID, 0)
	if err != nil || stream == nil {
		t.Fatal(err)

		return "", 0
	}

	defer func() { _ = stream.Close() }()

	var text strings.Builder

	code := -1

	for {
		event, err := stream.Next()
		if errors.Is(err, io.EOF) {
			return text.String(), code
		}

		if err != nil {
			t.Fatal(err)
		}

		_, _ = text.Write(event.Data)

		if event.Code != nil {
			code = *event.Code
		}
	}
}

// echoes runs a command with its input, output and exit status.
func echoes(t *testing.T, session *guestclient.Session) {
	t.Helper()

	execute(t, session, "one", "/bin/sh", "-c", "read line; echo got $line; echo oops >&2; exit 3")

	input, err := session.Input(t.Context(), "one")
	if err != nil || input == nil {
		t.Fatal(err)

		return
	}

	_, err = input.Write([]byte("typed\n"))
	if err != nil {
		t.Fatal(err)
	}

	err = input.CloseWrite(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	text, code := output(t, session, "one")
	if !strings.Contains(text, "got typed\n") || !strings.Contains(text, "oops\n") || code != 3 {
		t.Errorf("got %q with %d", text, code)
	}
}

// cancels ends a second command, whose process group the guest kills.
func cancels(t *testing.T, session *guestclient.Session) {
	t.Helper()

	execute(t, session, "two", "sleep", "600")

	canceled, err := session.CancelCallWithResponse(t.Context(), "two")
	if err != nil || canceled == nil {
		t.Fatal(err)
	}

	_, code := output(t, session, "two")
	if code != 128+int(syscall.SIGKILL) {
		t.Errorf("want the canceled command killed, got %d", code)
	}
}

// connection is a program's connection that the host has the streams of.
type connection struct {
	program *net.TCPConn
	got     io.ReadCloser
	send    *guestclient.Upload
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

// reported is the ID in the report of the connection to address, which has the name that the guest knows it by.
func reported(t *testing.T, reports *guestclient.Reports, address string) string {
	t.Helper()

	report, err := reports.Next()
	if err != nil {
		t.Fatal(err)
	}

	_, port, err := net.SplitHostPort(address)
	if err != nil || report.Name != model || strconv.Itoa(report.Port) != port {
		t.Fatalf("got the report %+v for %s", report, address)
	}

	return report.Id
}

func connectProgram(
	t *testing.T, session *guestclient.Session, reports *guestclient.Reports, address string,
) connection {
	t.Helper()

	program := dialProgram(t, address)
	connectionID := reported(t, reports, address)

	got, err := session.ConnectionOutput(t.Context(), connectionID)
	if err != nil || got == nil {
		t.Fatal(err)
	}

	send, err := session.ConnectionInput(t.Context(), connectionID)
	if err != nil || send == nil {
		t.Fatal(err)
	}

	return connection{program: program, got: got, send: send}
}

// pass writes data to one end and reads it from the other.
func pass(t *testing.T, writer io.Writer, reader io.Reader, data string) {
	t.Helper()

	done := make(chan error, 1)

	go func() {
		_, err := io.WriteString(writer, data)
		done <- err
	}()

	got := make([]byte, len(data))

	_, err := io.ReadFull(reader, got)

	err = errors.Join(err, <-done)
	if err != nil || string(got) != data {
		t.Fatalf("want %q, got %q and %v", data, got, err)
	}
}

func ended(t *testing.T, reader io.Reader) {
	t.Helper()

	rest, err := io.ReadAll(reader)
	if err != nil || len(rest) > 0 {
		t.Fatalf("want a clean end, got %q and %v", rest, err)
	}
}

// closeSending ends what the program receives, and checks that the program sees its end.
func closeSending(t *testing.T, carried connection) {
	t.Helper()

	closed := make(chan error, 1)
	go func() { closed <- carried.send.CloseWrite() }()

	ended(t, carried.program)

	err := <-closed
	if err != nil {
		t.Error(err)
	}
}

// programFirst ends what the program sends, and then what it receives.
func programFirst(t *testing.T, carried connection) {
	t.Helper()

	_ = carried.program.CloseWrite()

	ended(t, carried.got)
	pass(t, carried.send, carried.program, "late")
	closeSending(t, carried)
}

// hostFirst ends what the program receives, and then what it sends.
func hostFirst(t *testing.T, carried connection) {
	t.Helper()

	closeSending(t, carried)
	pass(t, carried.program, carried.got, "late")

	_ = carried.program.CloseWrite()

	ended(t, carried.got)
}

// refused is a connection that the host refuses, which the program sees as a reset.
func refused(
	t *testing.T,
	session *guestclient.Session,
	reports *guestclient.Reports,
	address string,
) {
	t.Helper()

	program := dialProgram(t, address)
	connectionID := reported(t, reports, address)

	closed, err := session.CloseConnectionWithResponse(t.Context(), connectionID)
	if err != nil || closed == nil {
		t.Fatal(err)
	}

	_, err = program.Read(make([]byte, 1))
	if !errors.Is(err, syscall.ECONNRESET) {
		t.Errorf("want the program reset, got %v", err)
	}
}

// connections carries a program's connection both ways, each direction ending on its own.
func connections(t *testing.T, session *guestclient.Session, address string) {
	t.Helper()

	reports, err := session.Connections(t.Context())
	if err != nil || reports == nil {
		t.Fatal(err)

		return
	}

	for _, end := range []func(*testing.T, connection){programFirst, hostFirst} {
		carried := connectProgram(t, session, reports, address)
		pass(t, carried.program, carried.got, "ping")
		pass(t, carried.send, carried.program, "pong")
		end(t, carried)
	}

	refused(t, session, reports, address)
}

// asks checks the guest's health and sets its clock.
func asks(t *testing.T, session *guestclient.Session) {
	t.Helper()

	health, err := session.HealthWithResponse(t.Context())
	if err != nil || health == nil || health.JSON200 == nil || health.JSON200.UptimeMs <= 0 {
		t.Fatal(err)
	}

	clock, err := session.SyncClockWithResponse(
		t.Context(),
		guestclient.Clock{Now: "2026-12-30T10:00:00Z"},
	)
	if err != nil || clock == nil {
		t.Fatal(err)
	}
}

// shutsDown saves the guest's disks, after which the guest ends without an error.
func shutsDown(t *testing.T, guest *guestEnd) {
	t.Helper()

	down, err := guest.session.ShutdownWithResponse(t.Context(), guestclient.Shutdown{GraceMs: nil})
	if err != nil || down == nil || down.JSON200 == nil ||
		!slices.Equal(down.JSON200.Saved, []guestclient.SavedDisk{guestclient.SavedDiskWorkspace}) {
		t.Fatal(err)
	}

	select {
	case err := <-guest.ran:
		if err != nil {
			t.Errorf("want a clean end, got %v", err)
		}
	case <-time.After(time.Minute):
		t.Fatal("the guest didn't end")
	}

	<-guest.saved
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
	if guest.session == nil {
		t.Fatal("no session")

		return
	}

	asks(t, guest.session)
	makeContainer(t, guest.session)

	names := <-guest.names
	if !slices.Equal(names, []string{model}) {
		t.Errorf("the network got %q", names)
	}

	echoes(t, guest.session)
	cancels(t, guest.session)
	connections(t, guest.session, <-guest.programs)
	gone(t, guest.folder)
	shutsDown(t, guest)
}
