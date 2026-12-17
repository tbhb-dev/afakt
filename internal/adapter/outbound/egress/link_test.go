// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package egress_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/support/muxconn"
)

func identity(t *testing.T) *tls.Config {
	t.Helper()

	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	var leaf x509.Certificate

	leaf.SerialNumber = big.NewInt(1)
	leaf.NotBefore = time.Now().Add(-time.Minute)
	leaf.NotAfter = time.Now().Add(time.Hour)
	leaf.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1)}
	leaf.DNSNames = []string{"pass.test", "blocked.test"}

	der, err := x509.CreateCertificate(rand.Reader, &leaf, &leaf, public, key)
	if err != nil {
		t.Fatal(err)
	}

	secret, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	write := func(kind string, data []byte) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "identity.pem")

		var block pem.Block

		block.Type = kind
		block.Bytes = data

		err := os.WriteFile(path, pem.EncodeToMemory(&block), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		return path
	}
	cert := write("CERTIFICATE", der)
	t.Setenv("AFAKT_LINK_CERT", cert)
	t.Setenv("AFAKT_LINK_CA", cert)
	t.Setenv("AFAKT_LINK_KEY", write("PRIVATE KEY", secret))

	cfg, err := muxconn.Credentials()
	if err == nil && cfg != nil {
		return cfg
	}

	t.Fatalf("load test identity: %v", err)

	return new(tls.Config)
}

//nolint:paralleltest // identity sets process-wide environment variables.
func TestWorkerLink(t *testing.T) {
	cfg := identity(t)
	stub := httptest.NewUnstartedServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}),
	)
	stub.TLS = cfg.Clone()
	stub.TLS.ClientAuth = tls.NoClientCert

	stub.StartTLS()
	defer stub.Close()

	address, stop, err := egress.Start(t.Context(), slog.Default(), stub.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	host, _, err := net.SplitHostPort(address)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		t.Fatalf("unsafe link address %q", address)
	}

	session, err := muxconn.Dial(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()

	var transport http.Transport

	transport.DialContext = func(context.Context, string, string) (net.Conn, error) { return session.Open() }

	var inner tls.Config

	inner.RootCAs = cfg.RootCAs
	inner.MinVersion = tls.VersionTLS13

	transport.TLSClientConfig = &inner
	defer transport.CloseIdleConnections()

	var client http.Client

	client.Transport = &transport
	client.Timeout = 5 * time.Second

	_, err = request(t, &client, "blocked.test")
	if err == nil {
		t.Fatal("accepted unlisted SNI")
	}

	status, err := request(t, &client, "pass.test")
	if err != nil || status != http.StatusNoContent {
		t.Fatalf("HTTPS status %d: %v", status, err)
	}
}

func request(t *testing.T, client *http.Client, host string) (int, error) {
	t.Helper()

	req, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"https://"+host+"/",
		http.NoBody,
	)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("HTTPS: %w", err)
	}

	_ = resp.Body.Close()

	return resp.StatusCode, nil
}

//nolint:paralleltest // identity sets process-wide environment variables.
func TestLinkRequiresClientCertificate(t *testing.T) {
	cfg := identity(t)

	address, stop, err := egress.Start(t.Context(), slog.Default(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	cfg.Certificates = nil

	var dialer tls.Dialer

	dialer.Config = cfg

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil || conn == nil {
		t.Errorf("dial link: %v", err)

		return
	}

	defer func() { _ = conn.Close() }()
	// TLS 1.3 can deliver the server's rejection after the client handshake.
	err = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err != nil {
		t.Fatal(err)
	}

	var b [1]byte

	_, err = conn.Read(b[:])
	if err == nil || !strings.Contains(err.Error(), "certificate required") {
		t.Fatalf("expected certificate rejection, got %v", err)
	}
}
