// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

// The workload proxy has the two modules together: workloads has a workload's credential and what answers its host,
// and the model proxy of models ends the encryption for that host.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	modelsproxy "go.tbhb.dev/afakt/internal/modules/models/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadsproxy "go.tbhb.dev/afakt/internal/modules/workloads/afaktworkloadproxy"
)

const (
	githubHost  = "api.github.com"
	githubToken = "test-token-which-must-stay-out-of-the-guest"
)

// selfSigned is a certificate for name that signs itself, and its key.
func selfSigned(t *testing.T, name string) tls.Certificate {
	t.Helper()

	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	template := new(x509.Certificate)
	template.SerialNumber = big.NewInt(1)
	template.NotBefore, template.NotAfter = time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	template.IsCA, template.BasicConstraintsValid = true, true
	template.KeyUsage = x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign
	template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	template.DNSNames = []string{name}

	der, err := x509.CreateCertificate(rand.Reader, template, template, public, key)
	if err != nil {
		t.Fatal(err)
	}

	var made tls.Certificate

	made.Certificate, made.PrivateKey = [][]byte{der}, key

	return made
}

var errNotTCP = errors.New("the connection to the site isn't TCP")

// onlySite connects to one address in the place of api.github.com.
type onlySite struct{ address string }

func (s onlySite) Dial(ctx context.Context, _ string, _ uint16) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", s.address)
	if err != nil {
		return nil, fmt.Errorf("dial the site: %w", err)
	}

	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		_ = conn.Close()

		return nil, errNotTCP
	}

	return tcp, nil
}

// document is the handover as the supervisor writes it on its proxy's standard input.
type document struct {
	WorkloadID       string   `json:"workloadId"`
	LLMProfile       string   `json:"llmProfile"`
	ServerSocket     string   `json:"serverSocket"`
	HostCertificate  []byte   `json:"hostCertificate"`
	HostKey          []byte   `json:"hostKey"`
	GuestCertificate []byte   `json:"guestCertificate"`
	Networks         []string `json:"networks"`
}

// values is what the supervisor writes after the document, once the proxy says that it's shut in.
type values struct {
	Credentials []credential `json:"credentials"`
}

type credential struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Token string `json:"token"`
}

// workloadWithAToken returns the proxy of the module workloads for a workload that has a token for GitHub, and whose
// api.github.com is a stand-in that answers only a request with that token.
func workloadWithAToken(t *testing.T) *workloadsproxy.Module {
	t.Helper()

	identity := selfSigned(t, githubHost)
	site := httptest.NewUnstartedServer(http.HandlerFunc(
		func(writer http.ResponseWriter, request *http.Request) {
			if request.Header.Get("Authorization") != "Bearer "+githubToken {
				writer.WriteHeader(http.StatusForbidden)

				return
			}

			_, _ = io.WriteString(writer, "authorized\n")
		},
	))
	site.TLS = new(tls.Config)
	site.TLS.MinVersion, site.TLS.Certificates = tls.VersionTLS12, []tls.Certificate{identity}
	site.StartTLS()
	t.Cleanup(site.Close)

	roots := x509.NewCertPool()
	roots.AddCert(site.Certificate())

	// With all three connections given, nothing shuts this process in. The test uses none of them.
	control, supervisor := net.Pipe()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return new(workloadsproxy.Module)
	}

	t.Cleanup(func() {
		_ = control.Close()
		_ = supervisor.Close()
		_ = listener.Close()
	})

	proxy, err := workloadsproxy.New(workloadsproxy.Deps{
		Handover: handedOver(t, identity), Ready: io.Discard, Log: slog.New(slog.DiscardHandler),
		Guests: listener, Control: control, Link: nil, Servers: listener,
		Outside: onlySite{address: site.Listener.Addr().String()}, Roots: roots, Shield: nil,
	})
	if err == nil {
		err = proxy.ShutIn()
	}

	if err != nil || proxy == nil {
		t.Fatal(err)

		return new(workloadsproxy.Module)
	}

	return proxy
}

// handedOver is what the supervisor gives its proxy. The keys of the link to the guest only have to be keys, here
// those of identity.
func handedOver(t *testing.T, identity tls.Certificate) io.Reader {
	t.Helper()

	key, err := x509.MarshalPKCS8PrivateKey(identity.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}

	made, err := json.Marshal(document{
		WorkloadID: "wl_1", LLMProfile: "claude-code:main", ServerSocket: "/nowhere/link.sock",
		HostCertificate: identity.Certificate[0], HostKey: key,
		GuestCertificate: identity.Certificate[0],
		Networks:         []string{"127.0.0.1/8"},
	})
	if err != nil {
		t.Fatal(err)
	}

	given, err := json.Marshal(values{Credentials: []credential{
		{Name: "github", Kind: workloads.GitHubTokenKind, Token: githubToken},
	}})
	if err != nil {
		t.Fatal(err)
	}

	return bytes.NewReader(append(made, given...))
}

// The model proxy answers the host of a credential with what the module workloads gives it: the program's own
// Authorization header never reaches the site, the workload's token does, and the program never sees it.
func TestTheModelProxyAnswersTheHostOfACredential(t *testing.T) {
	t.Parallel()

	proxy := workloadWithAToken(t)
	workload, profile, server := proxy.Workload()

	model, err := modelsproxy.New(modelsproxy.Deps{
		Log: slog.New(slog.DiscardHandler), WorkloadID: workload, Profile: profile,
		Server: server, Hosts: proxy.Hosts(),
	})
	if err != nil || model == nil {
		t.Fatal(err)

		return
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	ran := make(chan error, 1)

	go func() { ran <- model.Run(ctx) }()

	defer func() {
		cancel()

		err := <-ran
		if err != nil {
			t.Error(err)
		}
	}()

	status, answer := programAsks(ctx, t, model)
	if status != http.StatusOK || answer != "authorized\n" ||
		strings.Contains(answer, githubToken) {
		t.Errorf("got %d and %q", status, answer)
	}
}

// programAsks is one request of a program of the workload to api.github.com, which trusts the workload's authority.
func programAsks(ctx context.Context, t *testing.T, model *modelsproxy.Module) (int, string) {
	t.Helper()

	secured := connect(ctx, t, model)

	defer func() { _ = secured.Close() }()

	request, err := http.NewRequestWithContext(
		ctx, http.MethodGet, "https://"+githubHost+"/user", nil,
	)
	if err != nil || request == nil {
		t.Fatal(err)

		return 0, ""
	}

	request.Header.Set("Authorization", "Bearer placeholder")
	request.Close = true

	err = request.Write(secured)
	if err != nil {
		t.Fatal(err)
	}

	response, err := http.ReadResponse(bufio.NewReader(secured), request)
	if err != nil || response == nil {
		t.Fatal(err)

		return 0, ""
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	return response.StatusCode, string(body)
}

// connect is a program's connection to api.github.com through the model proxy, until ctx's deadline.
func connect(ctx context.Context, t *testing.T, model *modelsproxy.Module) *tls.Conn {
	t.Helper()

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(model.CertificatePEM()) {
		t.Fatal("the proxy has no certificate of an authority")
	}

	conn, err := model.Dial(ctx, githubHost, 443)
	if err != nil || conn == nil {
		t.Fatal(err)

		return new(tls.Conn)
	}

	deadline, _ := ctx.Deadline()

	err = conn.SetDeadline(deadline)
	if err != nil {
		t.Fatal(err)
	}

	config := new(tls.Config)
	config.RootCAs, config.ServerName, config.MinVersion = roots, githubHost, tls.VersionTLS13

	return tls.Client(conn, config)
}
