// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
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

// refuses wants the host to refuse each target but the model's.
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
	} {
		_, err := session.Dial(t.Context(), target.name, target.port)
		if _, refused := errors.AsType[*hostconn.TunnelError](err); !refused {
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

// From the guest's end to link.sock, only the model's name and port get through. The
// guest can't choose another workload or profile, and the end leaves no request open.
func TestModelOnly(t *testing.T) {
	t.Parallel()

	machine, ended := newMachine(t), make(chan struct{})
	log := filepath.Join(t.TempDir(), "model.log")

	model := vmprovider.Model{
		Profile: "claude-code:try", Socket: modelServer(t, ended), Log: log,
	}

	end, err := workload.ConnectModel("workload-1", model, &machine.config)
	if err != nil || end == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	_, session := machine.connect(t)

	refuses(t, session)

	err = ask(t, session, *machine.config.Create.CaCertificate)

	end()

	if err == nil {
		<-ended
	}

	late, _ := machine.config.Dial(t.Context(), "llm.afakt.internal", 443)

	// Without a log of its own, the workload doesn't start.
	_, taken := workload.ConnectModel("workload-2", model, &machine.config)
	lines, readErr := os.ReadFile(log) //nolint:gosec // The test's own file.

	if err != nil || readErr != nil || late != nil || !errors.Is(taken, os.ErrExist) ||
		strings.Count(string(lines), "refused") != 15 {
		t.Errorf("%v, %v, a connection after the end: %v, a second log: %v, and the log:\n%s",
			err, readErr, late, taken, lines)
	}
}
