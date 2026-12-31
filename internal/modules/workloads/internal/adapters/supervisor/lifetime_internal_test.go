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
	"slices"
	"strings"
	"testing"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

const (
	proxyLifetimeMode = "AFAKT_TEST_PROXY_LIFETIME"
	proxyPathVariable = "AFAKT_TEST_PROXY_PATH"
)

var errControlLost = errors.New("the control connection ended")

func TestKilledProxyEndsSession(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	instance := fixture.instance(ctx, http.StatusOK)

	got, err := fixture.supervisor.Supervise(ctx, instance)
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

	// An order after the proxy's end says that the guest is lost, and one that its caller gave up says so.
	_, err = sessionState.Health(ctx, guestv1.HealthParams{UnderscoreMeta: nil})
	if !errors.Is(err, control.ErrGuestLost) {
		t.Errorf("an order without a proxy got %v", err)
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()

	_, err = sessionState.Health(canceled, guestv1.HealthParams{UnderscoreMeta: nil})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled order got %v", err)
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

// verifyParentDeath starts a supervisor that takes a guest's connection and hands it to the built proxy, sends a
// request across, and then kills it.
func verifyParentDeath(t *testing.T, mode string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), testLimit)
	t.Cleanup(cancel)

	host, peer := linkIdentities(t)

	boot := new(vmprovider.Boot)
	boot.ID, boot.Identity = "wl_death", host
	boot.ServerSocket = filepath.Join(t.TempDir(), "unused.sock")

	document, err := describe(*boot)
	if err != nil {
		t.Fatal(err)
	}

	var config bytes.Buffer

	err = document.Encode(&config)
	if err != nil {
		t.Fatal(err)
	}

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	cmd := program(ctx, self)

	cmd.Env = append(os.Environ(),
		proxyLifetimeMode+"="+mode, proxyPathVariable+"="+realProxy(t, ""))
	cmd.Stdin, cmd.Stderr = &config, os.Stderr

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

	stop := context.AfterFunc(ctx, func() { _ = stdout.Close() })
	defer stop()

	lines := bufio.NewReader(stdout)
	machine := dialAsGuest(ctx, t, lines, peer)

	proveProxyEnds(ctx, t, lines, cmd.Process)
	receive(ctx, t, machine)
}

// dialAsGuest connects to the address on the supervisor's first line, and serves the guest's API there.
func dialAsGuest(
	ctx context.Context, t *testing.T, lines *bufio.Reader, peer guest.Identity,
) <-chan struct{} {
	t.Helper()

	address, err := lines.ReadString('\n')
	if err != nil {
		t.Fatal("the supervisor did not listen:", err)
	}

	conn, err := new(net.Dialer).DialContext(ctx, "tcp", strings.TrimSpace(address))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	handler, err := guest.New(guest.Deps{Guest: newTestGuest()})
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	machine := make(chan struct{})
	go func() {
		defer close(machine)

		_ = handler.Serve(ctx, conn, peer, mux)
	}()

	return machine
}

func proveProxyEnds(ctx context.Context, t *testing.T, lines *bufio.Reader, parent *os.Process) {
	t.Helper()

	line, err := lines.ReadString('\n')
	if err != nil || line != "ready\n" {
		t.Fatal("no request crossed the proxy:", line, err)
	}

	err = parent.Kill()
	if err != nil {
		t.Fatal(err)
	}

	// The proxy got this pipe for stderr. EOF proves that it
	// closed its copy after the supervisor was killed.
	_, err = io.Copy(io.Discard, lines)
	if err != nil || ctx.Err() != nil {
		t.Fatal("the proxy kept the supervisor's pipe open after its death")
	}
}

// runFixtureParent is a supervisor as far as the guest's sign-in: it takes the guest's connection, starts the
// built proxy, passes it on, and waits for the report.
func runFixtureParent() error {
	ctx, cancel := context.WithTimeout(context.Background(), testLimit)
	defer cancel()

	document, err := handover.Decode(os.Stdin)
	if err != nil {
		return err
	}

	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer func() { _ = listener.Close() }()

	_, err = fmt.Fprintln(os.Stdout, listener.Addr())
	if err != nil {
		return err
	}

	socket, accepted, err := acceptGuest(listener)
	if err != nil {
		return err
	}
	defer func() { _ = errors.Join(socket.Close(), accepted.Close()) }()

	links, guests, control, err := proxyproc.NewLinks()
	if err != nil {
		return err
	}
	defer func() { _ = links.Close() }()
	defer func() { _ = guests.Close() }()
	defer func() { _ = control.Close() }()

	ended, err := startFixtureProxy(ctx, links, document)
	if err != nil {
		return err
	}

	err = signInThrough(ctx, guests, socket, control)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintln(os.Stdout, "ready")
	if err == nil {
		<-ended
	}

	return err
}

// acceptGuest takes one connection of listener, and a descriptor of it for the proxy.
func acceptGuest(listener net.Listener) (*os.File, net.Conn, error) {
	accepted, err := listener.Accept()
	if err != nil {
		return nil, nil, fmt.Errorf("accept the guest: %w", err)
	}

	socket, err := proxyproc.GuestFile(accepted)
	if err != nil {
		return nil, nil, errors.Join(err, accepted.Close())
	}

	return socket, accepted, nil
}

// startFixtureProxy starts the built proxy, which writes to this program's standard output, and hands it document.
// In the mode with the control socket alone, nothing else ties its life to this program's.
func startFixtureProxy(
	ctx context.Context, links *proxyproc.Links, document handover.Document,
) (<-chan struct{}, error) {
	cmd := program(ctx, os.Getenv(proxyPathVariable))

	cmd.Env, cmd.Stderr = []string{}, os.Stdout
	links.Attach(cmd)

	tied := os.Getenv(proxyLifetimeMode) == "with parent-death enabled"
	if tied {
		proxyproc.KillWithParent(cmd)
	}

	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("open the proxy's input: %w", err)
	}

	err = cmd.Start()
	if err != nil {
		return nil, fmt.Errorf("start the proxy: %w", err)
	}

	if tied {
		_, err = proxyproc.LimitMemory(cmd.Process)
		if err != nil {
			return nil, err
		}
	}

	document.Inherited, err = links.Describe(cmd.Process)
	if err == nil {
		err = handOver(input, document)
	}

	ended := make(chan struct{})

	go func() {
		defer close(ended)

		_ = cmd.Wait()
	}()

	return ended, err
}

// signInThrough passes the guest's socket to the fixture proxy, and waits for the proxy to report the sign-in.
func signInThrough(
	ctx context.Context, guests net.Conn, socket *os.File, control net.Conn,
) error {
	err := sockets.Pass(guests, socket)
	if err != nil {
		return err
	}

	orders, err := openOrders(ctx, control)
	if err != nil {
		return err
	}

	_, _, err = signedIn(ctx, orders, time.After(testLimit))

	return err
}

// A proxy that went over its memory limit is the session's reason, and another one's end isn't.
func TestProxyEndNamesMemory(t *testing.T) {
	t.Parallel()

	ended := make(chan struct{})
	close(ended)

	for over, want := range map[bool]bool{true: true, false: false} {
		proxy := &proxyProcess{control: nil, done: ended, process: nil, overMemory: over}

		err := proxy.why(errControlLost)
		if !errors.Is(err, errControlLost) || errors.Is(err, vmprovider.ErrProxyMemory) != want {
			t.Errorf("over its limit %v: got %v", over, err)
		}
	}
}

// A claim without a command boots the container that the host made from the
// image's own command.
func TestSuperviseImageCommand(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	instance := fixture.instance(ctx, http.StatusOK)
	instance.Receipt.Command = []string{}
	instance.Create.Args = []string{"/usr/bin/image-default"}

	booted, err := fixture.supervisor.Supervise(ctx, instance)
	if err != nil || booted == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(booted.Close)

	create := receive(ctx, t, fixture.guest.created)
	if create == nil || !slices.Equal(create.Args, []string{"/usr/bin/image-default"}) {
		t.Fatalf("the guest got %+v", create)
	}
}

func TestExpiredReceiptDoesNotReachLinkOrGuest(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	instance := fixture.instance(ctx, http.StatusOK)
	instance.Receipt.Deadline = time.Unix(1, 0)
	listener := &observedListener{Listener: instance.Guest, accepts: 0}
	instance.ServerSocket, instance.Guest = filepath.Join(fixture.dir, "unreachable.sock"), listener

	_, err := fixture.supervisor.Supervise(ctx, instance)
	if !errors.Is(err, context.DeadlineExceeded) || listener.accepts != 0 {
		t.Fatalf("expired boot had %d accepts, returned %v", listener.accepts, err)
	}
}

func TestRunningReceiptDeadlineWithoutServer(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	instance := fixture.instance(ctx, http.StatusOK)
	instance.Receipt.Deadline = time.Now().Add(3 * time.Second)

	running, err := fixture.supervisor.Supervise(ctx, instance)
	if err != nil || running == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(running.Close)

	// Credentials are already handed over. Only the supervisor can end this
	// session now: the guest never reports an exit, and the link is gone.
	err = os.Remove(instance.ServerSocket)
	if err != nil {
		t.Fatal(err)
	}

	receive(ctx, t, running.Ended())

	if !errors.Is(running.Err(), context.DeadlineExceeded) {
		t.Fatalf("the receipt's deadline did not end the session: %v", running.Err())
	}

	fixture.noSecretInFiles()
}

// program is the command that runs the program at path.
func program(ctx context.Context, path string) *exec.Cmd { return exec.CommandContext(ctx, path) }
