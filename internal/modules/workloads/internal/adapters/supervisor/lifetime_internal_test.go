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

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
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

	cmd := exec.CommandContext(ctx, self) //nolint:gosec // This test's own binary, started again.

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

// runFixtureParent is a supervisor as far as the handover: it takes the guest's connection, starts the proxy, and
// sends one request across it.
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

	_, err = fmt.Fprintln(os.Stdout, listener.Addr())
	if err != nil {
		return err
	}

	socket, err := accept(ctx, listener)
	if err != nil {
		return err
	}
	defer func() { _ = socket.Close() }()

	links, control, err := proxyproc.NewLinks(socket)
	if err != nil {
		return err
	}
	defer func() { _ = links.Close() }()
	defer func() { _ = control.Close() }()

	//nolint:gosec // The proxy that this test's own setup built.
	cmd := exec.CommandContext(ctx, os.Getenv(proxyPathVariable))

	cmd.Env, cmd.Stderr = []string{}, os.Stdout
	links.Attach(cmd)

	if os.Getenv(proxyLifetimeMode) == "with parent-death enabled" {
		proxyproc.KillWithParent(cmd)
	}

	proxy, _, err := launchProxy(cmd, links, control, document)
	if err != nil {
		return err
	}

	err = sendAcross(ctx, control)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintln(os.Stdout, "ready")
	if err == nil {
		<-proxy.done
	}

	return err
}

// sendAcross sends one request to the guest through the proxy.
func sendAcross(ctx context.Context, control net.Conn) error {
	session, err := guestclient.ConnectPlain(ctx, control)
	if err != nil {
		return err
	}

	now := guestclient.Clock{Now: time.Now().UTC().Format(time.RFC3339Nano)}
	_, err = session.SyncClockWithResponse(ctx, now)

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
	instance.Create.Args = new([]string{"/usr/bin/image-default"})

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
