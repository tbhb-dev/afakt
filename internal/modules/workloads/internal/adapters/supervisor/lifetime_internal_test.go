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
	supervisorFixture = "supervisor-test-parent"
	proxyFixtureName  = "supervisor-proxy"
	proxyLifetimeMode = "AFAKT_TEST_PROXY_LIFETIME"
)

var errFixtureSocket = errors.New("the supervisor fixture needs a guest socket")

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

	document, err := describe(*boot)
	if err != nil {
		t.Fatal(err)
	}

	var config bytes.Buffer

	err = document.Encode(&config)
	if err != nil {
		t.Fatal(err)
	}

	fixtureParent(t, fixture.dir, fixture.supervisor.Proxy)

	cmd := exec.CommandContext(ctx, "./"+supervisorFixture)
	cmd.Dir = fixture.dir
	cmd.Env = []string{proxyLifetimeMode + "=" + mode}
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

	parent, err := proxyproc.SocketFile(accepted)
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

func fixtureParent(t *testing.T, dir, proxy string) {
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

	err = os.Symlink(proxy, filepath.Join(dir, proxyFixtureName))
	if err != nil {
		t.Fatal(err)
	}
}

// signInThrough gives the fixture proxy no credential, passes it the guest's socket, and waits for it to report the
// sign-in.
func signInThrough(
	ctx context.Context, proxy *proxyProcess, guests net.Conn, socket *os.File, control net.Conn,
) error {
	err := proxy.give(handover.Values{Credentials: nil})
	if err == nil {
		err = sockets.Pass(guests, socket)
	}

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

func runFixtureParent() error {
	ctx, cancel := context.WithTimeout(context.Background(), testLimit)
	defer cancel()

	socket := os.NewFile(handover.GuestsDescriptor, "guest")
	if socket == nil {
		return errFixtureSocket
	}
	defer func() { _ = socket.Close() }()

	document, err := handover.NewReader(os.Stdin).Document()
	if err != nil {
		return err
	}

	ends, err := openFixtureSockets()
	if err != nil {
		return err
	}
	defer ends.close()

	cmd := exec.CommandContext(ctx, "./"+proxyFixtureName)

	cmd.Env, cmd.Stderr, cmd.ExtraFiles = []string{}, os.Stdout, ends.proxys
	if os.Getenv(proxyLifetimeMode) == "with parent-death enabled" {
		proxyproc.KillWithParent(cmd)
	}

	proxy, err := launchProxy(cmd, ends.control, document)
	if err != nil {
		return err
	}

	err = signInThrough(ctx, proxy, ends.guests, socket, ends.control)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintln(os.Stdout, "ready")
	if err == nil {
		<-proxy.done
	}

	return err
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
	boots := 0
	instance.ServerSocket = filepath.Join(fixture.dir, "unreachable.sock")
	instance.Machine = func(context.Context) (net.Listener, error) {
		boots++

		return fixture.port, nil
	}

	_, err := fixture.supervisor.Supervise(ctx, instance)
	if !errors.Is(err, context.DeadlineExceeded) || boots != 0 {
		t.Fatalf("expired boot had %d boots, returned %v", boots, err)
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

// fixtureSockets are the proxy's ends of its three sockets, in the order of package handover, and the fixture's ends of
// the first two. The proxy gets no socket of the server.
type fixtureSockets struct {
	control, guests net.Conn
	proxys          []*os.File
}

func openFixtureSockets() (fixtureSockets, error) {
	var made fixtureSockets

	ends := make([]net.Conn, 0, 3)

	for range 3 {
		end, proxys, err := proxyproc.SocketPair()
		if err != nil {
			return made, err
		}

		ends, made.proxys = append(ends, end), append(made.proxys, proxys)
	}

	made.guests, made.control = ends[0], ends[1]

	return made, ends[2].Close()
}

func (s fixtureSockets) close() {
	_ = s.control.Close()
	_ = s.guests.Close()

	for _, file := range s.proxys {
		_ = file.Close()
	}
}
