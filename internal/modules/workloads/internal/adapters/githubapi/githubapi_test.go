// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package githubapi_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/githubapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

const madeUp = "a-made-up-value"

var (
	errSite    = errors.New("no")
	errQuoting = errors.New("a failure that quotes " + madeUp)
)

// The test makes these errors, and uses them as pointers.
var (
	_ error = (*net.OpError)(nil)
	_ error = (*net.DNSError)(nil)
)

// dialer connects each name to one address, and records what it was asked for.
type dialer struct {
	address string
	fails   error

	mutex sync.Mutex
	asked []string
}

func (d *dialer) Dial(ctx context.Context, name string, port uint16) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	d.mutex.Lock()
	d.asked = append(d.asked, name+":"+strconv.Itoa(int(port)))
	d.mutex.Unlock()

	if d.fails != nil {
		return nil, d.fails
	}

	var direct net.Dialer

	conn, err := direct.DialContext(ctx, "tcp", d.address)
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}

	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		return nil, errSite
	}

	return tcp, nil
}

// standIn is a TLS server in the place of a site, and what trusts its certificate.
func standIn(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *x509.CertPool) {
	t.Helper()

	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)

	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())

	return server, roots
}

func handlerFor(to connections.Dialer, roots *x509.CertPool, log io.Writer) http.Handler {
	return githubapi.New(githubapi.Config{
		Token: handover.NewToken(
			madeUp,
		),
		Dialer: to,
		Roots:  roots,
		Log:    slog.New(slog.NewJSONHandler(log, nil)),
	})
}

func ask(
	t *testing.T,
	handler http.Handler,
	method, host string,
	header http.Header,
) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequestWithContext(t.Context(), method, "/user", nil)
	request.Host = host
	maps.Copy(request.Header, header)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	return recorder
}

// Safety: a request for another host, a tunnel or an upgrade goes nowhere.
func TestOnlyRequestsForGitHubGoOn(t *testing.T) {
	t.Parallel()

	reach := new(dialer)
	reach.fails = errSite
	handler := handlerFor(reach, nil, io.Discard)

	for name, test := range map[string]struct {
		method, host string
		header       http.Header
		want         int
	}{
		"another host":       {http.MethodGet, "elsewhere.test", nil, http.StatusMisdirectedRequest},
		"no host":            {http.MethodGet, "", nil, http.StatusMisdirectedRequest},
		"a longer name":      {http.MethodGet, githubapi.Host + ".elsewhere.test", nil, http.StatusMisdirectedRequest},
		"a final dot":        {http.MethodGet, githubapi.Host + ".", nil, http.StatusMisdirectedRequest},
		"another port":       {http.MethodGet, githubapi.Host + ":8443", nil, http.StatusMisdirectedRequest},
		"a tunnel":           {http.MethodConnect, githubapi.Host, nil, http.StatusBadRequest},
		"an upgrade":         {http.MethodGet, githubapi.Host, http.Header{"Upgrade": {"h2c"}}, http.StatusBadRequest},
		"another spelling":   {http.MethodGet, "API.GitHub.com:443", nil, http.StatusBadGateway},
		"the name it wants":  {http.MethodGet, githubapi.Host, nil, http.StatusBadGateway},
		"and with its port ": {http.MethodGet, githubapi.Host + ":443", nil, http.StatusBadGateway},
	} {
		got := ask(t, handler, test.method, test.host, test.header)
		if got.Code != test.want || strings.Contains(got.Body.String(), madeUp) {
			t.Errorf("%s: got %d %s", name, got.Code, got.Body)
		}
	}

	if slices.ContainsFunc(
		reach.asked,
		func(target string) bool { return target != githubapi.Host+":443" },
	) {
		t.Errorf("dialed %q", reach.asked)
	}
}

// github is a TLS server with a certificate for api.github.com, and what trusts it.
func github(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *x509.CertPool) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil || key == nil {
		t.Fatal(err)

		return new(httptest.Server), nil
	}

	var template x509.Certificate

	template.SerialNumber, template.DNSNames = big.NewInt(1), []string{githubapi.Host}
	template.NotBefore, template.NotAfter = time.Unix(
		0,
		0,
	), time.Date(
		9999,
		1,
		1,
		0,
		0,
		0,
		0,
		time.UTC,
	)
	template.KeyUsage, template.IsCA = x509.KeyUsageDigitalSignature|x509.KeyUsageCertSign, true
	template.ExtKeyUsage, template.BasicConstraintsValid = []x509.ExtKeyUsage{
		x509.ExtKeyUsageServerAuth,
	}, true

	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	var certificate tls.Certificate

	certificate.Certificate, certificate.PrivateKey = [][]byte{der}, key

	server := httptest.NewUnstartedServer(handler)

	var config tls.Config

	config.Certificates, config.MinVersion = []tls.Certificate{certificate}, tls.VersionTLS12
	server.TLS = &config
	server.StartTLS()
	t.Cleanup(server.Close)

	roots := x509.NewCertPool()
	roots.AddCert(leaf)

	return server, roots
}

// Safety: the program's Authorization header doesn't reach the site, in a header or in a trailer. The site is asked
// for api.github.com, whatever the request's address was.
func TestTheTokenTakesThePlaceOfAProgramsOwn(t *testing.T) {
	t.Parallel()

	seen := make(chan *http.Request, 1)
	server, roots := github(t, func(_ http.ResponseWriter, request *http.Request) {
		_, _ = io.Copy(io.Discard, request.Body) // The trailers come after the body.
		seen <- request
	})
	reach := new(dialer)
	reach.address = server.Listener.Addr().String()

	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
		"https://elsewhere.test/user", strings.NewReader("body"))
	request.Host, request.ContentLength = githubapi.Host, -1
	request.Header.Add("Authorization", "token one")
	request.Header.Add("Authorization", "token two")
	request.Header.Set("Proxy-Authorization", "token four")
	request.Header.Set(
		"Connection",
		"Authorization",
	) // A header that names itself for this hop only.
	request.Trailer = http.Header{"Authorization": {"token three"}}

	recorder := httptest.NewRecorder()
	handlerFor(reach, roots, io.Discard).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("got %d %s", recorder.Code, recorder.Body)
	}

	got := <-seen
	if got.Host != githubapi.Host || got.URL.Path != "/user" ||
		!slices.Equal(got.Header.Values("Authorization"), []string{"Bearer " + madeUp}) ||
		got.Header.Get(
			"Proxy-Authorization",
		) != "" || len(got.Trailer.Values("Authorization")) != 0 {
		t.Errorf("the site got %s %s with %v and %v", got.Host, got.URL, got.Header, got.Trailer)
	}
}

// Safety: a site without a certificate for api.github.com gets no request, and the log doesn't quote the token.
func TestAnotherCertificateGetsNoToken(t *testing.T) {
	t.Parallel()

	reached := false
	server, roots := standIn(t, func(http.ResponseWriter, *http.Request) { reached = true })
	reach := new(dialer)
	reach.address = server.Listener.Addr().String()

	var log bytes.Buffer

	got := ask(t, handlerFor(reach, roots, &log), http.MethodGet, githubapi.Host, nil)
	if got.Code != http.StatusBadGateway || reached {
		t.Errorf("got %d, and the site was reached: %t", got.Code, reached)
	}

	if !strings.Contains(log.String(), "the site's certificate") ||
		strings.Contains(log.String(), madeUp) {
		t.Errorf("the log is %q", log.String())
	}
}

// Safety: what the log says of a failed request quotes nothing of it.
func TestTheLogQuotesNoRequest(t *testing.T) {
	t.Parallel()

	var log bytes.Buffer

	reach := new(dialer)
	reach.fails = errQuoting
	_ = ask(t, handlerFor(reach, nil, &log), http.MethodGet, githubapi.Host, nil)

	if !strings.Contains(log.String(), "an error of type") ||
		strings.Contains(log.String(), madeUp) {
		t.Errorf("the log is %q", log.String())
	}

	log.Reset()

	broken := new(net.OpError)
	broken.Op, broken.Net, broken.Err = "dial", "tcp", errSite
	reach.fails = broken
	_ = ask(t, handlerFor(reach, nil, &log), http.MethodGet, githubapi.Host, nil)

	unknown := new(net.DNSError)
	unknown.Err, unknown.Name = "no such host", githubapi.Host
	reach.fails = unknown
	_ = ask(t, handlerFor(reach, nil, &log), http.MethodGet, githubapi.Host, nil)

	for _, want := range []string{"dial tcp: no", "lookup api.github.com: no such host"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("the log lacks %q: %q", want, log.String())
		}
	}
}
