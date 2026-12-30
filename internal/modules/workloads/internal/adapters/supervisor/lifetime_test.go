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

func TestKilledProxyEndsSession(t *testing.T) {
	t.Parallel()

	w := newWorld(t, realProxy)
	start := w.start(http.StatusOK)

	got, err := w.supervisor.Supervise(w.ctx, start)
	if err != nil || got == nil {
		t.Fatal(err)

		return
	}
	t.Cleanup(got.Close)

	s, ok := got.(*session)
	if !ok {
		t.Fatal("unexpected session type")

		return
	}

	if err := s.proxy.process.Kill(); err != nil {
		t.Fatal(err)
	}
	receive(t, w.ctx, s.Ended())

	if s.Err() == nil {
		t.Fatal("the supervisor treated proxy death as a successful command")
	}
}

func TestProxyDiesWithSupervisor(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"with the control socket alone", "with parent-death enabled"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			w := newWorld(t, realProxy)
			parent, machine := testGuestSocket(w)
			defer func() { _ = parent.Close() }()

			boot := new(vmprovider.Boot)
			boot.ID, boot.Identity, boot.ServerSocket = "wl_death", w.host, filepath.Join(
				w.dir,
				"unused.sock",
			)

			document, err := describe(*boot)
			if err != nil {
				t.Fatal(err)
			}
			var config bytes.Buffer
			if err := document.Encode(&config); err != nil {
				t.Fatal(err)
			}

			cmd := exec.CommandContext(w.ctx, fixtureParent(t, w.dir), w.supervisor.Proxy, mode)
			cmd.ExtraFiles = []*os.File{parent}
			cmd.Stdin, cmd.Stderr = &config, w.supervisor.Stderr
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = stdout.Close() }()

			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			}()

			_ = parent.Close()
			stop := context.AfterFunc(w.ctx, func() { _ = stdout.Close() })
			defer stop()

			lines := bufio.NewReader(stdout)
			if line, err := lines.ReadString('\n'); err != nil || line != "ready\n" {
				t.Fatal("the proxy did not get ready")
			}

			if err := cmd.Process.Kill(); err != nil {
				t.Fatal(err)
			}

			// The proxy inherited this pipe for stderr. EOF proves that it
			// closed its copy following the supervisor's SIGKILL.
			if _, err := io.Copy(io.Discard, lines); err != nil || w.ctx.Err() != nil {
				t.Fatal("the proxy kept the supervisor's pipe open after SIGKILL")
			}
			receive(t, w.ctx, machine)
		})
	}
}

func testGuestSocket(w *world) (*os.File, <-chan struct{}) {
	w.t.Helper()

	listener := localSocket(w.t, "death")
	if listener == nil {
		w.t.Fatal("no test listener")
		return nil, nil
	}
	conn, err := new(net.Dialer).DialContext(w.ctx, "unix", listener.Addr().String())
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { _ = conn.Close() })

	accepted, err := listener.Accept()
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = accepted.Close() }()

	parent, err := proxyproc.GuestFile(accepted)
	if err != nil {
		w.t.Fatal(err)
	}

	handler, err := guest.New(guest.Deps{Guest: w.guest})
	if err != nil {
		w.t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	machine := make(chan struct{})
	go func() {
		defer close(machine)
		_ = handler.Serve(w.ctx, conn, w.peer, mux)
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
	if err := os.Symlink(self, path); err != nil {
		t.Fatal(err)
	}

	return path
}

func runFixtureParent() error {
	if len(os.Args) != 3 {
		return errors.New("the supervisor fixture needs the proxy and the lifetime mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), testLimit)
	defer cancel()

	socket := os.NewFile(handover.GuestDescriptor, "guest")
	if socket == nil {
		return errors.New("the supervisor fixture needs a guest socket")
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

	w := newWorld(t, realProxy)
	start := w.start(http.StatusOK)
	start.Receipt.Deadline = time.Unix(1, 0)
	listener := &observedListener{Listener: start.Guest, accepts: 0}
	start.ServerSocket, start.Guest = filepath.Join(w.dir, "unreachable.sock"), listener

	_, err := w.supervisor.Supervise(w.ctx, start)
	if !errors.Is(err, context.DeadlineExceeded) || listener.accepts != 0 {
		t.Fatalf("expired boot had %d accepts, returned %v", listener.accepts, err)
	}
}
