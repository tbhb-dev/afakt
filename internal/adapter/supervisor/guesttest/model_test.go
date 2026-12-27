// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/supervisor/supervisortest"
	"go.tbhb.dev/afakt/internal/bootstrap/workload"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
)

// modelServer answers on a link.sock with what the supervisor says about the workload.
// It then waits until the supervisor ends the request, and closes ended.
func modelServer(t *testing.T, ended chan struct{}) string {
	t.Helper()

	folder, err := os.MkdirTemp("/tmp", "afakt-") //nolint:usetesting // Short socket path.
	path := filepath.Join(folder, "link.sock")
	listener, listenErr := new(net.ListenConfig).Listen(t.Context(), "unix", path)

	if errors.Join(err, listenErr) != nil {
		t.Fatal(err, listenErr)
	}

	answer := func(writer http.ResponseWriter, request *http.Request) {
		//nolint:gosec // No browser reads it.
		_, _ = fmt.Fprintln(writer,
			request.Header["Afakt-Workload-Id"], request.Header["Afakt-Profile"])
		_ = http.NewResponseController(writer).Flush()

		<-request.Context().Done()
		close(ended)
	}

	server := httptest.NewUnstartedServer(http.HandlerFunc(answer))
	server.Listener = listener
	server.Config.Protocols = new(http.Protocols)
	server.Config.Protocols.SetUnencryptedHTTP2(true)
	server.Start()
	t.Cleanup(func() { server.Close(); _ = os.RemoveAll(folder) })

	return path
}

// refuses checks that each target gets a status without the host's reason.
func refuses(t *testing.T, session *hostconn.Session) {
	t.Helper()

	for _, target := range []struct {
		name string
		port uint16
	}{
		{"llm.afakt.internal", 80},
		{"api.afakt.internal", 443},
		{"api.anthropic.com", 443},
		{"router", 443},
		{"wpad", 80},
		{"localhost", 443},
		{"nas.local", 445},
		{"127.0.0.1", 443},
		{"0x7f.1", 443},
		{"2130706433", 443},
		{"10.0.0.1", 22},
		{"169.254.169.254", 80},
		{"::1", 443},
		{"::ffff:10.0.0.1", 443},
		{"64:ff9b::a00:1", 443},
		{"missing.example", 443},
	} {
		_, err := session.Dial(t.Context(), target.name, target.port)
		refusal, ok := errors.AsType[*hostconn.TunnelError](err)

		if !ok || refusal.StatusCode != http.StatusBadGateway {
			t.Errorf("%v: %v", target, err)
		}
	}
}

// ask names another workload and profile in a request to the model, and reads until
// the answer has the right ones.
func ask(t *testing.T, session *hostconn.Session, certificate string) error {
	t.Helper()

	tunnel, err := session.Dial(t.Context(), "llm.afakt.internal", 443)
	if err != nil || tunnel == nil {
		return errors.Join(err)
	}

	config := new(tls.Config)
	config.ServerName, config.RootCAs = "llm.afakt.internal", x509.NewCertPool()
	config.MinVersion = tls.VersionTLS13
	config.RootCAs.AppendCertsFromPEM([]byte(certificate))

	conn := tls.Client(tunnel, config)
	_, err = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: llm.afakt.internal\r\n"+
		"Afakt-Workload-Id: other\r\nAfakt-Profile: claude-code:other\r\n\r\n")

	answer, text := make([]byte, 1000), ""
	for err == nil && !strings.Contains(text, "[workload-1] [claude-code:try]\n") {
		var count int

		count, err = conn.Read(answer)
		text += string(answer[:count])
	}

	return errors.Join(err)
}

var errMissingAddress = errors.New("test resolver found no address")

type missingResolver struct{}

func (missingResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return nil, errMissingAddress
}

func publicStandIn(t *testing.T) supervisortest.DialFunc {
	t.Helper()

	near, far := net.Pipe()

	t.Cleanup(func() { _, _ = near.Close(), far.Close() })

	go func() { _, _ = io.Copy(far, far) }()

	config := egress.Config{Policy: nil, Resolver: missingResolver{}, Timeout: 0}
	missing := egress.New(config)

	return func(ctx context.Context, name string, port uint16) (guestconn.Conn, error) {
		switch {
		case name == "public.example" && port == 8443:
			return supervisortest.Upstream{Conn: near}, nil
		case name == "missing.example":
			_, err := missing.Dial(ctx, name, port)

			return nil, err //nolint:wrapcheck // This pretends to be the public dialer.
		default:
			return nil, net.ErrClosed
		}
	}
}

func checkPublicEcho(t *testing.T, session *hostconn.Session) {
	t.Helper()

	public, err := session.Dial(t.Context(), "public.example", 8443)
	if err != nil || public == nil {
		panic(err)
	}
	defer func() { _ = public.Close() }()

	_ = public.SetDeadline(time.Now().Add(5 * time.Second))

	_, sent := io.WriteString(public, "ok")
	data := make([]byte, 2)
	_, received := io.ReadFull(public, data)

	if sent != nil || received != nil || string(data) != "ok" {
		t.Errorf("public echo %q: %v, %v", data, sent, received)
	}
}

// TestModelOnly checks that the model route stays bound to the workload and
// profile while a public tunnel can also carry traffic.
func TestModelOnly(t *testing.T) {
	t.Parallel()

	machine, ended := supervisortest.New(t), make(chan struct{})
	machine.Config.Dial = publicStandIn(t)
	log := filepath.Join(t.TempDir(), "model.log")

	model := vmprovider.Model{
		Profile: "claude-code:try", Socket: modelServer(t, ended), Log: log,
	}

	end, err := workload.ConnectModel("workload-1", model, &machine.Config)
	if err != nil || end == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	_, session := machine.Connect(t)

	refuses(t, session)
	checkPublicEcho(t, session)

	err = ask(t, session, *machine.Config.Create.CaCertificate)

	end()

	if err == nil {
		<-ended
	}

	late, _ := machine.Config.Dial.Dial(t.Context(), "llm.afakt.internal", 443)

	// Without a log of its own, the workload doesn't start.
	_, taken := workload.ConnectModel("workload-2", model, &machine.Config)
	lines, readErr := os.ReadFile(log) //nolint:gosec // The test's own file.

	if err != nil || readErr != nil || late != nil || !errors.Is(taken, os.ErrExist) ||
		strings.Count(string(lines), "refused") != 16 {
		t.Errorf("%v, %v, a connection after the end: %v, a second log: %v, and the log:\n%s",
			err, readErr, late, taken, lines)
	}
}
