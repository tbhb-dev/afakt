// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream/llmupstreamtest"
	"go.tbhb.dev/afakt/internal/domain/network"
)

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
// each request to seen, byte for byte, and answers it with reply.
func recordProvider(t *testing.T, name, reply string, seen chan<- string) llmupstream.Options {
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

					_, _ = io.WriteString(conn, reply)
				}

				_ = far.Close()
			}()

			return near, nil
		},
	}
}

// A request from a workload with each kind of profile goes through the server to that
// profile's own provider, with the credential of that profile in place of the
// placeholder. The details of each provider are the gateway's tests.
func TestProfilesReachTheirProvider(t *testing.T) {
	t.Parallel()

	const reply = "HTTP/1.1 200 OK\r\nContent-Length: 6\r\n\r\ntheirs"

	for profile, test := range map[string]struct{ provider, request, token, account string }{
		"claude-code:try": {providerName, modelMessage, routeValue, ""},
		"codex:try": {
			chatGPT,
			"POST /backend-api/codex/responses" + codexHead + "chatgpt-account-id: placeholder\r\n" +
				"content-length: 2\r\n\r\n{}",
			codexAccess, codexAccount,
		},
		"agy:try": {
			agyAPIHost,
			"POST /v1internal:streamGenerateContent?alt=sse" + agyHead + "Content-Length: 2\r\n\r\n{}",
			routeValue, "",
		},
	} {
		seen := make(chan string, 1)
		ask := harness(t, serveModels(t, recordProvider(t, test.provider, reply, seen),
			new(httpapi.Requests)), profile)
		want := strings.NewReplacer(
			"Bearer placeholder", "Bearer "+test.token,
			"account-id: placeholder", "account-id: "+test.account,
			"Host: "+network.ModelName, "Host: "+test.provider,
			"host: "+network.ModelName, "host: "+test.provider,
		).Replace(test.request)

		answer := ask(test.request)
		body, err := io.ReadAll(answer.Body)
		requireOK(t, err)
		requireOK(t, answer.Body.Close())

		if sent := <-seen; sent != want || string(body) != "theirs" {
			t.Errorf("%s: the provider got\n%q\nwant\n%q\nand the harness got %q", profile, sent, want, body)
		}
	}
}
