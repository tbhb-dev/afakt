// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
)

const supervisorFixture = "supervisor-test-parent"

var (
	errFixtureArguments = errors.New("the supervisor fixture needs the proxy and the lifetime mode")
	errFixtureSocket    = errors.New("the supervisor fixture needs a guest socket")
)

func TestKilledProxyEndsSession(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	start := fixture.start(ctx, http.StatusOK)

	got, err := fixture.supervisor.Supervise(ctx, start)
	if err != nil || got == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(got.Close)

	sessionState, ok := got.(*session)
	if !ok {
		t.Fatal("unexpected session type")

		return
	}

	err = sessionState.proxy.process.Kill()
	if err != nil {
		t.Fatal(err)
	}

	receive(ctx, t, sessionState.Ended())

	if sessionState.Err() == nil {
		t.Fatal("the supervisor treated proxy death as a successful command")
	}
}

func TestProxyDiesWithSupervisor(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"with the control socket alone", "with parent-death enabled"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			verifyParentDeath(t, mode)
		})
	}
}

func verifyParentDeath(t *testing.T, mode string) {
	t.Helper()

	ctx, fixture := newWorld(t, realProxy)

	parent, machine := testGuestSocket(ctx, fixture)
	defer func() { _ = parent.Close() }()

	boot := new(vmprovider.Boot)
	boot.ID, boot.Identity, boot.ServerSocket = "wl_death", fixture.host, filepath.Join(
		fixture.dir,
		"unused.sock",
	)

	boot.Receipt.LLMProfile = "claude-code:main" // The model proxy needs a profile.

	document, err := describe(*boot)
	if err != nil {
		t.Fatal(err)
	}

	var config bytes.Buffer

	err = document.Encode(&config)
	if err != nil {
		t.Fatal(err)
	}

	// #nosec G204 -- Launches only the fixture and built proxy.
	cmd := exec.CommandContext(
		ctx,
		fixtureParent(t, fixture.dir),
		fixture.supervisor.Proxy,
		mode,
	)
	cmd.ExtraFiles = []*os.File{parent}
	cmd.Stdin, cmd.Stderr = &config, fixture.supervisor.Stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = stdout.Close() }()

	err = cmd.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	_ = parent.Close()

	proveProxyEnds(ctx, t, stdout, cmd.Process)
	receive(ctx, t, machine)
}

func proveProxyEnds(ctx context.Context, t *testing.T, stdout io.ReadCloser, parent *os.Process) {
	t.Helper()

	stop := context.AfterFunc(ctx, func() { _ = stdout.Close() })
	defer stop()

	lines := bufio.NewReader(stdout)

	line, err := lines.ReadString('\n')
	if err != nil || line != "ready\n" {
		t.Fatal("the proxy did not get ready")
	}

	err = parent.Kill()
	if err != nil {
		t.Fatal(err)
	}

	// The proxy inherited this pipe for stderr. EOF proves that it
	// closed its copy following the supervisor's SIGKILL.
	_, err = io.Copy(io.Discard, lines)
	if err != nil || ctx.Err() != nil {
		t.Fatal("the proxy kept the supervisor's pipe open after SIGKILL")
	}
}

func testGuestSocket(ctx context.Context, fixture *world) (*os.File, <-chan struct{}) {
	fixture.t.Helper()

	listener := localSocket(ctx, fixture.t, "death")
	if listener == nil {
		fixture.t.Fatal("no test listener")

		return nil, nil
	}

	conn, err := new(net.Dialer).DialContext(ctx, "unix", listener.Addr().String())
	if err != nil {
		fixture.t.Fatal(err)
	}

	fixture.t.Cleanup(func() { _ = conn.Close() })

	accepted, err := listener.Accept()
	if err != nil {
		fixture.t.Fatal(err)
	}
	defer func() { _ = accepted.Close() }()

	parent, err := proxyproc.GuestFile(accepted)
	if err != nil {
		fixture.t.Fatal(err)
	}

	handler, err := guest.New(guest.Deps{Guest: fixture.guest})
	if err != nil {
		fixture.t.Fatal(err)
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	machine := make(chan struct{})
	go func() {
		defer close(machine)

		_ = handler.Serve(ctx, conn, fixture.peer, mux)
	}()

	return parent, machine
}

func fixtureParent(t *testing.T, dir string) string {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, supervisorFixture)

	err = os.Symlink(self, path)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func runFixtureParent() error {
	if len(os.Args) != 3 {
		return errFixtureArguments
	}

	ctx, cancel := context.WithTimeout(context.Background(), testLimit)
	defer cancel()

	socket := os.NewFile(handover.GuestDescriptor, "guest")
	if socket == nil {
		return errFixtureSocket
	}
	defer func() { _ = socket.Close() }()

	document, err := handover.Decode(os.Stdin)
	if err != nil {
		return err
	}

	control, child, err := proxyproc.SocketPair()
	if err != nil {
		return err
	}
	defer func() { _ = control.Close() }()
	defer func() { _ = child.Close() }()

	// #nosec G204 G702 -- Argv names the test's built proxy.
	cmd := exec.CommandContext(ctx, os.Args[1])

	cmd.Env, cmd.Stderr, cmd.ExtraFiles = []string{}, os.Stdout, []*os.File{socket, child}
	if os.Args[2] == "with parent-death enabled" {
		proxyproc.KillWithParent(cmd)
	}

	proxy, _, err := launchProxy(cmd, control, document)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintln(os.Stdout, "ready")
	if err == nil {
		<-proxy.done
	}

	return err
}

func TestExpiredReceiptDoesNotReachLinkOrGuest(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	start := fixture.start(ctx, http.StatusOK)
	start.Receipt.Deadline = time.Unix(1, 0)
	listener := &observedListener{Listener: start.Guest, accepts: 0}
	start.ServerSocket, start.Guest = filepath.Join(fixture.dir, "unreachable.sock"), listener

	_, err := fixture.supervisor.Supervise(ctx, start)
	if !errors.Is(err, context.DeadlineExceeded) || listener.accepts != 0 {
		t.Fatalf("expired boot had %d accepts, returned %v", listener.accepts, err)
	}
}

func TestRunningReceiptDeadlineWithoutServer(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	start := fixture.start(ctx, http.StatusOK)
	start.Receipt.Deadline = time.Now().Add(3 * time.Second)

	running, err := fixture.supervisor.Supervise(ctx, start)
	if err != nil || running == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(running.Close)

	// Credentials are already handed over. Only the supervisor can end this
	// session now: the guest never reports an exit, and the link is gone.
	err = os.Remove(start.ServerSocket)
	if err != nil {
		t.Fatal(err)
	}

	receive(ctx, t, running.Ended())

	if !errors.Is(running.Err(), context.DeadlineExceeded) {
		t.Fatalf("the receipt's deadline did not end the session: %v", running.Err())
	}

	fixture.noSecretInFiles()
}
