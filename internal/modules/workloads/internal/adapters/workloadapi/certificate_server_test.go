// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The certificate of a workload, as a supervisor gets it from a server's own authority
// and its own routes of the workload API, over TLS on loopback.

package workloadapi_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	workloadserver "go.tbhb.dev/afakt/internal/httpapi/workload"
	"go.tbhb.dev/afakt/internal/modules/identity"
	identityserver "go.tbhb.dev/afakt/internal/modules/identity/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/guestcheck"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

// theirs is a second workload of the same server.
const theirs = "workload_01kc000000e008000000000000b2"

var errBusy = errors.New("the store is busy")

// serverKeys stands for the server's secret store.
type serverKeys struct {
	secrets.ServerKeys

	stored map[string][]byte
}

func (k serverKeys) WriteServerKey(_ context.Context, name string, key secrets.Bytes) error {
	k.stored[name] = key.Reveal()

	return nil
}

func (k serverKeys) ReadServerKey(_ context.Context, name string) (secrets.Bytes, error) {
	key, found := k.stored[name]
	if !found {
		return secrets.Bytes{}, secrets.ErrSecretNotFound
	}

	return secrets.NewBytes(key), nil
}

func (serverKeys) ListServerKeys(context.Context) ([]string, error) { return nil, nil }

type held struct{}

func (held) Held(context.Context) error { return nil }

func (held) Release() error { return nil }

// issuer is what a server calls of its authority here.
type issuer interface {
	Bundle() (identity.Bundle, error)
	ServerCertificate(ctx context.Context) (*tls.Certificate, error)
	TokenKeys(ctx context.Context) (map[string]crypto.PublicKey, error)
	WorkloadToken(ctx context.Context, wanted identity.WorkloadToken) (identity.Token, error)
	WorkloadCertificate(
		ctx context.Context, workloadID string, request secrets.Bytes,
	) (*x509.Certificate, error)
}

// deployment is one server: its authority, and its workload API with the checks of a
// token that the server makes. Its records say that every instance is current.
type deployment struct {
	issuer
	workloadserver.Instances // No test asks for credentials or a record.
	workloadserver.Models    // No model request gets past the check of its caller.

	handler *http.ServeMux
	caller  func(*http.Request) (httpserver.Caller, error)
	address string
	// unsigned is how many certificate requests the authority can't sign for now.
	unsigned atomic.Int32
	// skew is how far the authority's clock is ahead of the guest's when it signs a
	// workload's certificate, and ahead has it for that moment.
	skew  time.Duration
	ahead atomic.Int64
}

func (d *deployment) WorkloadCertificate(
	ctx context.Context, workloadID string, request secrets.Bytes,
) (*x509.Certificate, error) {
	if d.unsigned.Add(-1) >= 0 {
		return nil, errBusy
	}

	d.ahead.Store(int64(d.skew))
	defer d.ahead.Store(0)

	certificate, err := d.issuer.WorkloadCertificate(ctx, workloadID, request)

	return certificate, errors.Join(err)
}

func (d *deployment) TrustBundle(context.Context) ([]byte, error) {
	bundle, err := d.bundle()
	if err != nil {
		return nil, err
	}

	data, err := bundle.Marshal()

	return data, errors.Join(err)
}

func (d *deployment) Token(
	ctx context.Context, authorization secrets.Bytes, audience identity.Audience,
) (workloadserver.Proof, error) {
	bundle, errBundle := d.bundle()
	keys, errKeys := d.TokenKeys(ctx)

	checked, err := spiffe.CheckWorkloadToken(
		spiffe.NewSecret(string(authorization.Reveal())), bundle.TrustDomain(),
		spiffe.Service(audience),
		func(id string) (crypto.PublicKey, bool) {
			key, found := keys[id]

			return key, found
		},
	)

	err = errors.Join(errBundle, errKeys, err)
	if err != nil {
		return workloadserver.Proof{}, workloadserver.ErrProofRefused
	}

	return workloadserver.Proof{
		WorkloadID: checked.Subject.Part(), Instance: checked.Instance,
		VouchedAt: checked.VouchedAt,
	}, nil
}

func (*deployment) Current(context.Context, string, int64) (workloads.CurrentInstance, error) {
	var current workloads.CurrentInstance

	current.ID = instanceID

	return current, nil
}

// RefuseModelRequest answers a model request that has no token.
func (*deployment) RefuseModelRequest(writer http.ResponseWriter, status int, _, _ string) {
	writer.WriteHeader(status)
}

// EnterRequest leaves a request as it is, because no instance ends here.
func (*deployment) EnterRequest(ctx context.Context, _ string) (context.Context, func()) {
	return ctx, func() {}
}

func (d *deployment) bundle() (spiffe.Bundle, error) {
	kept, err := d.Bundle()
	if err != nil {
		return spiffe.Bundle{}, errors.Join(err)
	}

	domain, err := spiffe.ParseTrustDomain(kept.TrustDomain)
	if err != nil {
		return spiffe.Bundle{}, errors.Join(err)
	}

	return spiffe.NewBundle(domain, kept.Sequence, kept.Authorities...)
}

// authorize gives server its authority, with a database and a key store of its own.
func authorize(t *testing.T, server *deployment) {
	t.Helper()

	database, err := sqlite.Open(t.Context(), sqlitetest.Path(t), identityserver.Migrations())
	if err != nil || database == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = database.Close() })

	var deps identityserver.Deps

	deps.Config, deps.DB = identity.DefaultConfig(), database.For("identity")
	deps.DeploymentID, deps.Log = database.DeploymentID, slog.New(slog.DiscardHandler)
	deps.Keys = serverKeys{ServerKeys: nil, stored: map[string][]byte{}}
	deps.Hold = ownership.Hold{Lock: held{}, Path: "", Sole: true}
	deps.Now = func() time.Time { return time.Now().Add(time.Duration(server.ahead.Load())) }

	module, err := identityserver.New(deps)
	if err != nil || module == nil {
		t.Fatal(err)

		return
	}

	err = module.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	server.issuer = module.Issuer()
}

// newDeployment makes a server with an authority of its own, which listens nowhere yet.
func newDeployment(t *testing.T) *deployment {
	t.Helper()

	server := new(deployment)
	authorize(t, server)

	handler, err := workloadserver.New(workloadserver.Deps{
		Log: slog.New(slog.DiscardHandler),
		API: &workloadserver.API{
			Proofs: server, Instances: server, Requests: server, Models: server,
			Authority: server, VouchClock: time.Now,
		},
	})
	if err != nil || handler == nil {
		t.Fatal(err)

		return server
	}

	server.handler, server.caller = http.NewServeMux(), handler.Caller
	handler.RegisterHTTP(server.handler)

	// A port that's free now, for the server and for one that starts there later.
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return server
	}

	server.address = listener.Addr().String()

	err = listener.Close()
	if err != nil {
		t.Fatal(err)
	}

	return server
}

// run starts the server at its address, and returns what stops it again.
func (d *deployment) run(t *testing.T) func() {
	t.Helper()

	server := httpserver.New(slog.New(slog.DiscardHandler), d.handler, httpserver.Options{
		Addresses: []string{d.address}, Caller: d.caller,
		TLS: spiffe.WorkloadAPIConfig(func() (*tls.Certificate, error) {
			return d.ServerCertificate(context.Background())
		}),
	})

	ctx, stop := context.WithCancel(context.Background())

	err := server.Start(ctx)
	if err != nil {
		stop()
		t.Fatal(err)
	}

	done := make(chan error, 1)

	go func() { done <- server.Run(ctx) }()

	halt := func() {
		stop()

		err := <-done
		if err != nil {
			t.Error(err)
		}

		done <- nil
	}
	t.Cleanup(halt)

	return halt
}

// access is what a worker gives the supervisor of this workload's instance.
func (d *deployment) access(t *testing.T, workloadID string) handover.Access {
	t.Helper()

	token, errToken := d.WorkloadToken(t.Context(), identity.WorkloadToken{
		WorkloadID: workloadID, Instance: 1, Audience: identity.AudienceWorkloadAPI,
		VouchedAt: time.Now(),
	})
	bundle, errBundle := d.TrustBundle(t.Context())
	kept, errKept := d.Bundle()

	err := errors.Join(errToken, errBundle, errKept)
	if err != nil {
		t.Fatal(err)
	}

	return handover.Access{
		Token: handover.NewToken(string(token.Value.Reveal())), TrustDomain: kept.TrustDomain,
		TrustBundle: bundle, Origin: "https://" + d.address,
	}
}

// guestOf is the guest's own check, with the boot files of this workload.
func guestOf(t *testing.T, access handover.Access, workloadID string) guestcheck.Host {
	t.Helper()

	domain, errDomain := spiffe.ParseTrustDomain(access.TrustDomain)
	bundle, errBundle := spiffe.ParseBundle(domain, access.TrustBundle)
	wanted, errID := spiffe.WorkloadID(domain, workloadID)

	err := errors.Join(errDomain, errBundle, errID)
	if err != nil {
		t.Fatal(err)
	}

	// The server's one authority.
	block := &pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: bundle.Authorities()[0].Raw}

	host, err := guestcheck.Parse(pem.EncodeToMemory(block), []byte(wanted.String()+"\n"))
	if err != nil {
		t.Fatal(err)
	}

	return host
}

// signIn is the handshake of a host with this certificate and the guest's end of it, on
// loopback.
func signIn(t *testing.T, host tls.Certificate, guest *tls.Config) error {
	t.Helper()

	var config tls.Config

	config.MinVersion, config.NextProtos = tls.VersionTLS13, []string{"h2"}
	config.Certificates = []tls.Certificate{host}

	listener, err := tls.Listen("tcp", "127.0.0.1:0", &config)
	if err != nil || listener == nil {
		t.Fatal(err)

		return nil // For the nil analyzer.
	}

	defer func() { _ = listener.Close() }()

	go func() {
		conn, err := listener.Accept()
		if err == nil {
			_, _ = conn.Write([]byte{0}) // Runs the handshake.
			_ = conn.Close()
		}
	}()

	dialer := tls.Dialer{NetDialer: nil, Config: guest}

	conn, err := dialer.DialContext(t.Context(), "tcp", listener.Addr().String())
	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(conn.Close())
}

// Never: a certificate for another workload. The server takes only the key from a
// request, so that one that names another workload gets the token's own ID, and each
// guest accepts its own host alone.
//
// Requirement 01mb5g7km2fm9s1apprgt9hsjj, own-host-only.
func TestNoCertificateOfAnotherWorkload(t *testing.T) {
	t.Parallel()

	server := newDeployment(t)
	server.run(t)

	hosts := map[string]tls.Certificate{}

	for own, other := range map[string]string{mine: theirs, theirs: mine} {
		hosts[own] = ownAlone(t, server.access(t, own), own, other)
	}

	guest := guestOf(t, server.access(t, mine), mine)

	err := signIn(t, hosts[mine], guest.ClientConfig())
	if err != nil {
		t.Fatal(err)
	}

	err = signIn(t, hosts[theirs], guest.ClientConfig())
	if err == nil {
		t.Error("the guest took the other workload's certificate")
	}
}

// ownAlone asks with own's token for the certificate of own, which it returns, and
// then for one of other, in the supervisor's way and in a hostile one.
func ownAlone(t *testing.T, access handover.Access, own, other string) tls.Certificate {
	t.Helper()

	host, err := obtain(t, access, own)
	if err != nil {
		t.Fatal(err)
	}

	_, err = obtain(t, access, other)
	if err == nil || !strings.Contains(err.Error(), "check of its subject") {
		t.Errorf("a certificate of the other workload: %v", err)
	}

	named := askNaming(t, access, other)
	if len(named.URIs) != 1 || !strings.HasSuffix(named.URIs[0].Path, "/"+own) ||
		named.Subject.String() != "" || len(named.DNSNames) != 0 {
		t.Errorf("the certificate has %v, %q, %v", named.URIs, named.Subject, named.DNSNames)
	}

	return host
}

// naming is a certificate request that names another workload in each way that it can.
func naming(t *testing.T, access handover.Access, other string) workload.TokenRequest {
	t.Helper()

	var (
		template x509.CertificateRequest
		body     workload.TokenRequest
	)

	key, _ := spiffetest.NewKey(t)
	named, errURI := url.Parse("spiffe://" + access.TrustDomain + "/workload/" + other)
	template.Subject.CommonName = other
	template.URIs, template.DNSNames = []*url.URL{named}, []string{other}
	der, errRequest := x509.CreateCertificateRequest(rand.Reader, &template, key.Reveal())

	err := errors.Join(errURI, errRequest)
	if err != nil {
		t.Fatal(err)
	}

	block := &pem.Block{Type: "CERTIFICATE REQUEST", Headers: nil, Bytes: der}
	body.CertificateRequest = new(workload.CertificateRequest(pem.EncodeToMemory(block)))

	return body
}

// askNaming sends the request of [naming], and returns the certificate that the
// server signs.
func askNaming(t *testing.T, access handover.Access, other string) x509.Certificate {
	t.Helper()

	var none x509.Certificate

	domain, errDomain := spiffe.ParseTrustDomain(access.TrustDomain)
	bundle, errBundle := spiffe.ParseBundle(domain, access.TrustBundle)
	wire, errClient := workload.NewFromConfig(sdk.Config{
		Address: access.Origin, Socket: "", CheckPeer: nil, Timeout: testLimit, MaxAnswer: 0,
		TLS: spiffe.ClientConfig(func() spiffe.Bundle { return bundle }, nil),
	})

	err := errors.Join(errDomain, errBundle, errClient)
	if err != nil || wire == nil {
		t.Fatal(err)

		return none
	}

	answer, err := wire.IssueWorkloadTokensWithResponse(t.Context(), naming(t, access, other),
		func(_ context.Context, request *http.Request) error {
			request.Header.Set("Authorization", "Bearer "+access.Token.Reveal())

			return nil
		})
	if err != nil || answer == nil || answer.JSON200 == nil || answer.JSON200.Certificate == nil {
		t.Fatal(err)

		return none
	}

	block, _ := pem.Decode([]byte(*answer.JSON200.Certificate))
	if block == nil {
		t.Fatal("no certificate")

		return none
	}

	signed, err := x509.ParseCertificate(block.Bytes)
	if err != nil || signed == nil {
		t.Fatal(err)

		return none
	}

	return *signed
}

// Never: a start that fails for no reason. A server that's away for 5 seconds, that
// restarts, or that can't sign for a moment still gives the certificate.
func TestCertificateAfterAnOutage(t *testing.T) {
	t.Parallel()

	const outage = 5 * time.Second

	server := newDeployment(t)
	access := server.access(t, mine)
	began := time.Now()
	answered := make(chan error, 1)

	go func() {
		_, err := obtain(t, access, mine)
		answered <- err
	}()

	time.Sleep(outage)

	stop := server.run(t)

	err := <-answered
	if err != nil || time.Since(began) < outage {
		t.Fatalf("after %s: %v", time.Since(began), err)
	}

	stop()
	server.unsigned.Store(2)
	server.run(t)

	_, err = obtain(t, access, mine)
	if err != nil || server.unsigned.Load() >= 0 {
		t.Fatalf("after a restart and two answers with 503: %v", err)
	}
}

// Never: a start that fails for no reason. A guest whose clock is three hours behind the
// server's signs in with the certificate that the server signed, which by that clock
// isn't valid yet.
//
// Requirement 01mb5g7p7gfrqvchs6japjwd5y, host-check-with-wrong-clock.
func TestGuestThreeHoursBehindSignsIn(t *testing.T) {
	t.Parallel()

	server := newDeployment(t)
	server.skew = 3 * time.Hour
	server.run(t)

	access := server.access(t, mine)

	certificate, err := obtain(t, access, mine)
	if err != nil {
		t.Fatal(err)
	}

	signed, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil || signed == nil || time.Until(signed.NotBefore) < 2*time.Hour {
		t.Fatalf("the certificate isn't from the guest's future: %v", err)
	}

	err = signIn(t, certificate, guestOf(t, access, mine).ClientConfig())
	if err != nil {
		t.Fatal(err)
	}
}

// Never: a certificate that opens a door at the server. The worker API's end of the
// handshake refuses a workload's certificate. The workload API never asks for one, and
// answers no request without a token.
//
// Requirement 01mb5jw1c2fm29sq12q7sczxxn, proof-of-another-kind.
func TestCertificateOpensNoDoor(t *testing.T) {
	t.Parallel()

	server := newDeployment(t)
	server.run(t)

	certificate, errCertificate := obtain(t, server.access(t, mine), mine)
	bundle, errBundle := server.bundle()

	err := errors.Join(errCertificate, errBundle)
	if err != nil {
		t.Fatal(err)
	}

	client := spiffe.ClientConfig(
		func() spiffe.Bundle { return bundle }, spiffetest.Source(&certificate),
	)

	refused := atWorkerAPI(t, server, client.Clone())

	refusal, ok := errors.AsType[*spiffe.RefusalError](refused)
	if !ok || refusal.Check != spiffe.CheckSubject {
		t.Errorf("the worker API took the workload's certificate: %v", refused)
	}

	atWorkloadAPI(t, "https://"+server.address, client)
}

// atWorkloadAPI asks each route of the workload API with the certificate of client and
// no token.
func atWorkloadAPI(t *testing.T, address string, client *tls.Config) {
	t.Helper()

	transport, err := sdk.New(sdk.Config{
		Address: address, Socket: "", CheckPeer: nil, Timeout: testLimit, MaxAnswer: 0,
		TLS: client,
	})
	if err != nil || transport == nil {
		t.Fatal(err)

		return
	}

	defer transport.CloseIdleConnections()

	for route := range workloadserver.Routes() {
		method, path, _ := strings.Cut(route, " ")

		request, err := http.NewRequestWithContext(
			t.Context(), method,
			transport.URL()+strings.Replace(path, "{id}", instanceID, 1), http.NoBody,
		)
		if err != nil {
			t.Fatal(err)
		}

		response, err := transport.Do(request)
		if response != nil {
			_ = response.Body.Close()
		}

		answered, ok := errors.AsType[*sdk.Error](err)
		if !ok || answered.Status != http.StatusUnauthorized {
			t.Errorf("%s %s with the certificate alone: %v", method, path, err)
		}
	}
}

// atWorkerAPI shows the certificate of client to a listener with the TLS of the server's
// worker API, and returns why the server's end of the handshake failed.
func atWorkerAPI(t *testing.T, server *deployment, client *tls.Config) error {
	t.Helper()

	bundle, err := server.bundle()
	if err != nil {
		t.Fatal(err)
	}

	listener, err := tls.Listen("tcp", "127.0.0.1:0", spiffe.WorkerAPIConfig(
		func() spiffe.Bundle { return bundle },
		func() (*tls.Certificate, error) { return server.ServerCertificate(context.Background()) },
	))
	if err != nil || listener == nil {
		t.Fatal(err)

		return nil
	}

	defer func() { _ = listener.Close() }()

	refused := make(chan error, 1)

	go func() {
		conn, err := listener.Accept()
		if err == nil {
			if secured, ok := conn.(*tls.Conn); ok {
				err = secured.HandshakeContext(t.Context())
			}

			_ = conn.Close()
		}

		refused <- err
	}()

	dialer := tls.Dialer{NetDialer: nil, Config: client}

	conn, err := dialer.DialContext(t.Context(), "tcp", listener.Addr().String())
	if err == nil {
		defer func() { _ = conn.Close() }()
	}

	return <-refused
}
