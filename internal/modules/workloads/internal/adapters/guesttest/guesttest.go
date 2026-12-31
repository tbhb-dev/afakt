// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package guesttest drives a guest through the workload's host-side client.
package guesttest

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/guestclient"
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// Drive exercises the guest API up through shutdown. Captured returns the
// program endpoint after the guest configures its network, and ask is what the
// guest's resolver asks the host with.
func Drive(
	t *testing.T, conn net.Conn, host tls.Certificate, guest []byte, model string,
	captured func() string, dial func(*testing.T, string) *net.TCPConn,
	ask func(query []byte) ([]byte, error),
) {
	t.Helper()

	session, err := guestclient.Connect(
		t.Context(),
		conn,
		guestclient.Identity{Certificate: host, Guest: guest},
	)
	if err != nil || session == nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = session.Close() }()

	asks(t, session)
	makeContainer(t, session, model)
	echoes(t, session)
	cancels(t, session)
	connections(t, session, captured(), model, dial)
	looksUp(t, session, ask)
	shutsDown(t, session)
}

// makeContainer creates and starts a container that's held open for commands.
func makeContainer(t *testing.T, session *guestclient.Session, model string) {
	t.Helper()

	const digestBytes = 32

	names := []string{model}
	rules := guestclient.TaskSecurity{Landlock: guestclient.LandlockRulesNone}

	created, err := session.CreateContainerWithResponse(t.Context(), guestclient.ContainerCreate{
		Name:          "main",
		Disk:          "image",
		Digest:        "sha256:" + strings.Repeat("ab", digestBytes),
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

// reported is the ID in the report of the connection to address, which has the name that the guest knows it by.
func reported(t *testing.T, reports *guestclient.Reports, address, model string) string {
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
	t *testing.T, session *guestclient.Session, reports *guestclient.Reports,
	program *net.TCPConn, address, model string,
) connection {
	t.Helper()

	connectionID := reported(t, reports, address, model)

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
	program *net.TCPConn,
	address, model string,
) {
	t.Helper()

	connectionID := reported(t, reports, address, model)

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
func connections(
	t *testing.T, session *guestclient.Session, address, model string,
	dial func(*testing.T, string) *net.TCPConn,
) {
	t.Helper()

	reports, err := session.Connections(t.Context())
	if err != nil || reports == nil {
		t.Fatal(err)

		return
	}

	for _, end := range []func(*testing.T, connection){programFirst, hostFirst} {
		carried := connectProgram(t, session, reports, dial(t, address), address, model)
		pass(t, carried.program, carried.got, "ping")
		pass(t, carried.send, carried.program, "pong")
		end(t, carried)
	}

	refused(t, session, reports, dial(t, address), address, model)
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

// looksUp carries a query of the guest's resolver to the host, and the host's answer back.
func looksUp(t *testing.T, session *guestclient.Session, ask func([]byte) ([]byte, error)) {
	t.Helper()

	lookups, err := session.Lookups(t.Context())
	if err != nil || lookups == nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = lookups.Close() }()

	// The host doesn't read the message here, so any bytes of a header's length do.
	query := []byte("\x12\x34 the program's query")
	answered := make(chan []byte, 1)

	go func() {
		answer, err := ask(query)
		if err != nil {
			t.Error(err)
		}

		answered <- answer
	}()

	got, err := lookups.Next()
	if err != nil || got == nil {
		t.Fatal(err)

		return
	}

	if len(got) != len(query) || string(got[2:]) != string(query[2:]) {
		t.Fatalf("got the query %q", got)
	}

	answer := append(slices.Clone(got[:2]), " the host's answer"...)

	err = lookups.Answer(answer)
	if err != nil {
		t.Fatal(err)
	}

	if back := <-answered; string(back) != "\x12\x34 the host's answer" {
		t.Errorf("the program got %q", back)
	}
}

// shutsDown saves the guest's disks, after which the guest ends without an error.
func shutsDown(t *testing.T, session *guestclient.Session) {
	t.Helper()

	down, err := session.ShutdownWithResponse(t.Context(), guestclient.Shutdown{GraceMs: nil})
	if err != nil || down == nil || down.JSON200 == nil ||
		!slices.Equal(down.JSON200.Saved, []guestclient.SavedDisk{guestclient.SavedDiskWorkspace}) {
		t.Fatal(err)
	}
}
