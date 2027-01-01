// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The routes over TLS 1.3 on loopback, as the server of the programs serves them.

package af_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const (
	session = "DELETE /v1/auth/session"

	signedInAnswer = "200 "
	signedOut      = "204 "
	noAnswer       = "no answer"
)

// running is a stand behind a listener with the TLS and the options of the server.
type running struct {
	*stand

	url    string
	routes []string // Each pattern on the mux.
}

// recorder keeps the patterns of the routes that a mux gets.
type recorder struct {
	*http.ServeMux

	routes []string
}

// HandleFunc adds a route.
func (r *recorder) HandleFunc(
	pattern string, handle func(http.ResponseWriter, *http.Request),
) {
	r.routes = append(r.routes, pattern)
	r.ServeMux.HandleFunc(pattern, handle)
}

// listen starts the af API of a new stand.
func listen(t *testing.T) *running {
	t.Helper()

	server, handler := newStand(t)
	made := &running{stand: server, url: "", routes: nil}
	log := slog.New(slog.NewTextHandler(made.logs, nil))
	mux := &recorder{ServeMux: http.NewServeMux(), routes: nil}
	handler.RegisterHTTP(mux)
	// A route that's added later has the check of the mux too.
	mux.HandleFunc(later, func(writer http.ResponseWriter, request *http.Request) {
		_ = http.NewResponseController(writer).Flush()

		<-request.Context().Done()

		_, _ = io.WriteString(writer, context.Cause(request.Context()).Error())
	})

	options := handler.Options()
	options.Addresses = []string{"127.0.0.1:0"}
	options.TLS = spiffe.AFAPIConfig(made.ca.Trust(t), spiffetest.Source(made.ca.Server(t)))
	made.url = made.serve(httpserver.New(log, mux.ServeMux, options))
	made.routes = mux.routes

	return made
}

// Logout implements af.SignIns.
func (s *stand) Logout(
	ctx context.Context, afID string, presented *x509.Certificate,
) error {
	s.beforeLogout()

	s.mu.Lock()
	defer s.mu.Unlock()

	switch {
	case ctx.Err() != nil: // As the transaction of a cut request fails.
		return fmt.Errorf("begin: %w", ctx.Err())
	case s.database != nil:
		return s.database
	case s.logoutError != nil:
		return s.logoutError
	case s.keys[afID] != string(presented.RawSubjectPublicKeyInfo):
		return identity.ErrAFNotSignedIn
	}

	delete(s.keys, afID)
	s.requests.End(afID, "")

	return nil
}

// serve runs a server until the test ends, and returns its address.
func (s *running) serve(server *httpserver.Server) string {
	err := server.Start(s.t.Context())
	if err != nil {
		s.t.Fatal(err)
	}

	done := make(chan error, 1)

	go func() { done <- server.Run(s.t.Context()) }()

	s.t.Cleanup(func() {
		err := <-done
		if err != nil {
			s.t.Error(err)
		}
	})

	listening := regexp.MustCompile(`address=(127\.0\.0\.1:\d+)`)

	for range 1000 {
		if found := listening.FindStringSubmatch(s.logs.String()); len(found) == 2 {
			return "https://" + found[1]
		}

		time.Sleep(10 * time.Millisecond)
	}

	s.t.Fatal("no listener")

	return ""
}

// client shows this certificate, or none, and keeps its connection.
func (s *running) client(certificate *tls.Certificate) *http.Client {
	var source spiffe.CertificateSource
	if certificate != nil {
		source = spiffetest.Source(certificate)
	}

	transport := new(http.Transport)
	transport.TLSClientConfig = spiffe.ClientConfig(s.ca.Trust(s.t), source)
	transport.ForceAttemptHTTP2 = true
	s.t.Cleanup(transport.CloseIdleConnections)

	client := new(http.Client)
	client.Transport = transport

	return client
}

// signIn makes the sign-in with this ID, and returns a client with its certificate.
func (s *running) signIn(afID string) *http.Client {
	return s.client(s.issue(afID))
}

// ask sends a request, and returns the status and the problem's code of the answer.
// A connection that the server doesn't take has no answer.
func (s *running) ask(
	client *http.Client, route string, body io.Reader, headers ...string,
) (string, map[string]any) {
	s.t.Helper()

	status, raw := s.askRaw(client, route, body, headers...)
	if status == 0 {
		return noAnswer, nil
	}

	var fields map[string]any

	_ = json.Unmarshal(raw, &fields)
	code, _ := fields["code"].(string)

	return strconv.Itoa(status) + " " + code, fields
}

// askRaw also keeps answers whose bodies aren't problem documents.
func (s *running) askRaw(
	client *http.Client, route string, body io.Reader, headers ...string,
) (int, []byte) {
	s.t.Helper()

	method, path, _ := bytes.Cut([]byte(route), []byte(" "))

	request, err := http.NewRequestWithContext(
		s.t.Context(), string(method), s.url+string(path), body,
	)
	if err != nil || request == nil {
		s.t.Fatal(err)

		return 0, nil // For the nil analyzer.
	}

	for _, value := range headers {
		request.Header.Add("Authorization", value)
	}

	answer, err := client.Do(request)
	if err != nil {
		return 0, nil
	}

	defer func() { _ = answer.Body.Close() }()

	raw, err := io.ReadAll(answer.Body)
	if err != nil {
		s.t.Fatal(err)
	}

	return answer.StatusCode, raw
}

// expect asks, and checks the status and the code.
func (s *running) expect(client *http.Client, route, want string) map[string]any {
	s.t.Helper()

	got, fields := s.ask(client, route, nil)
	if got != want {
		s.t.Errorf("%s: %q, want %q", route, got, want)
	}

	return fields
}
