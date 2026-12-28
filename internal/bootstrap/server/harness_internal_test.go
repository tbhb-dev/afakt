// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream/llmupstreamtest"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/network"
)

const unixNetwork = "unix"

// Capture the actual ephemeral ports without reserving and releasing a port.
type listenerLog struct {
	slog.Handler

	addresses chan string
}

func (l listenerLog) Handle(ctx context.Context, record slog.Record) error {
	// First, because a test that has the addresses can read the log.
	err := l.Handler.Handle(ctx, record)

	if record.Message == "listening" {
		record.Attrs(func(attr slog.Attr) bool {
			if attr.Key == "address" {
				l.addresses <- attr.Value.String()
			}

			return true
		})
	}

	return err //nolint:wrapcheck // slog ignores it, and no test looks at it.
}

func (l listenerLog) WithAttrs(attrs []slog.Attr) slog.Handler {
	return listenerLog{l.Handler.WithAttrs(attrs), l.addresses}
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// socketFolder returns a private folder whose path is short enough for a socket.
func socketFolder(t *testing.T) string {
	t.Helper()

	//nolint:usetesting // Bazel's own folder is too long for a socket.
	folder, err := os.MkdirTemp("/tmp", "afakt")
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, os.RemoveAll(folder)) })

	return folder
}

// askForDump asks this process for a stack dump, on a system that has the signal. If the
// server doesn't catch it, the test's process ends.
func askForDump(t *testing.T) {
	t.Helper()

	self, err := os.FindProcess(os.Getpid())
	requireOK(t, err)

	if self.Signal(syscall.Signal(0)) == nil {
		requireOK(t, self.Signal(syscall.SIGQUIT))
	}
}

func listenerConfig(host, socket string) config.Config {
	var unset config.Config

	return config.Config{
		Addresses:            unset.Addresses,
		Folders:              unset.Folders,
		PostgresPasswordFile: "", NATSCredsFile: "", WebhookSecretFile: "",
		Version: "test",

		Port: 0, Source: "test", WorkerName: "",
		Server: config.Server{
			API: host, Socket: socket,
			UnauthenticatedBinds: []string{"loopback", "unix", "100.64.0.0/10"},
		},
	}
}

func TestRunRefusesWildcard(t *testing.T) {
	t.Parallel()

	addresses := make(chan string, 1)
	log := slog.New(listenerLog{slog.Default().Handler(), addresses})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	err := Run("")(ctx, log, listenerConfig("0.0.0.0", ""))
	if !errors.Is(err, config.ErrBind) {
		t.Errorf("Run: %v, want ErrBind", err)
	}

	select {
	case address := <-addresses:
		t.Errorf("refused listener started on %s", address)
	default:
	}
}

// readRequest returns the next request on conn with all its bytes, or nothing at the end.
func readRequest(conn io.Reader) string {
	var raw bytes.Buffer

	// A harness sends one request at a time, so the reader takes no byte of the next.
	request, err := http.ReadRequest(bufio.NewReader(io.TeeReader(conn, &raw)))
	if err != nil {
		return ""
	}

	_, _ = io.Copy(io.Discard, request.Body)

	return raw.String()
}

// recordProvider returns the options to reach a provider at name that sends
// each request to seen, byte for byte, and answers it with what comes from replies.
func recordProvider(
	t *testing.T, name string, seen chan<- string, replies <-chan string,
) llmupstream.Options {
	t.Helper()

	config, roots := llmupstreamtest.Certify(t, name)

	return llmupstream.Options{
		Roots: roots,
		Dial: func(_ context.Context, _, address string) (net.Conn, error) {
			if address != name+":443" {
				t.Errorf("connected to %s", address)
			}

			near, far := net.Pipe()

			go func() {
				conn := tls.Server(far, config)
				for raw := readRequest(conn); raw != ""; raw = readRequest(conn) {
					seen <- raw

					_, _ = io.WriteString(conn, <-replies)
				}

				_ = far.Close()
			}()

			return near, nil
		},
	}
}

// The whole way, from a harness to the provider and back. Only the placeholder of a
// request changes, and what's about the harness's own connection. No header, value,
// status, or byte of the body of an answer is lost, added, or changed. The order and case
// of its header names can change, because HTTP gives neither a meaning. The first request
// is from Claude Code 2.1.346, with a made-up session, device, and folder.
func TestHarnessUnaltered(t *testing.T) {
	t.Parallel()

	recorded, err := os.ReadFile("testdata/claude-code.http")
	requireOK(t, err)

	const host = " HTTP/1.1\r\nx-B: 2\r\nHost: " + network.ModelName + "\r\nX-a: 1\r\n"

	atProvider := strings.NewReplacer("Bearer placeholder", "Bearer "+routeValue,
		"Host: "+network.ModelName, "Host: "+providerName, "Connection: keep-alive\r\n", "")
	seen, replies := make(chan string, 1), make(chan string, 1)
	upstream := recordProvider(t, providerName, seen, replies)
	ask := harness(t, serveModels(t, upstream, new(httpapi.Requests)), "claude-code:try")

	for request, reply := range map[string]string{
		string(recorded):         "401 Unauthorized\r\nContent-Length: 6\r\nSet-Cookie: a=b\r\n\r\ntheirs",
		"HEAD /" + host + "\r\n": "404 Not Found\r\nContent-Length: 9\r\nx-two: 2\r\nX-ONE: 1\r\n\r\n",
		"GET //v1/any%2Froute?x=1" + host + "Authorization: Bearer placeholder\r\n\r\n": "307 " +
			"Temporary Redirect\r\nContent-Length: 0\r\nLocation: https://" + hostile + "/\r\n\r\n",
		"DELETE /v1/files/a" + host + "X-Api-Key: their-own\r\ncontent-length: 2\r\n\r\n{}": "204 " +
			"No Content\r\nSet-Cookie: c=d\r\nSet-Cookie: a=b\r\nAfakt-Any: 1\r\n\r\n",
	} {
		reply = "HTTP/1.1 " + reply
		replies <- reply

		got := text(t, ask(request)) //nolint:bodyclose // text closes it.
		if sent, want := <-seen, atProvider.Replace(request); sent != want {
			t.Errorf("the provider got\n%q\nwant\n%q", sent, want)
		}

		//nolint:bodyclose // text closes it.
		if want := text(t, readAnswer(t, strings.NewReader(reply), request)); got != want {
			t.Errorf("the harness got\n%s\nwant\n%s", got, want)
		}
	}
}

// text returns the whole answer, with its header names sorted and in one case. Values of
// the same name keep their order.
func text(t *testing.T, answer *http.Response) string {
	t.Helper()

	var whole strings.Builder

	requireOK(t, errors.Join(answer.Write(&whole), answer.Body.Close()))

	return whole.String()
}
