// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The routes to join over real TLS on loopback, with stand-ins for the records,
// the authority and the checks of proofs.
package worker_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/worker"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	api "go.tbhb.dev/afakt/sdk/go/worker"
)

const (
	trustDomain = "spiffe://test.example.com"
	bundleText  = `{"keys":[],"spiffe_sequence":1}`
	serverVer   = "1.2.3"
	// The ID of each join token.
	joinID = "join-id"
	// The worker that was there before each test.
	oldWorker = "worker_01jzzzzzzzzzzzzzzzzzzzzzzz"
)

var errBroken = errors.New("the stand-in is broken")

// unused stands in for the module of workloads, which no route here calls.
type unused struct {
	worker.Workloads
	worker.Patches
}

// stand is the records, the authority and the checks of proofs of one server.
type stand struct {
	t *testing.T

	mu  sync.Mutex
	now time.Time

	caKey  *ecdsa.PrivateKey
	caCert *x509.Certificate

	// Records.
	workers map[string]workloads.WorkerRecord
	keys    map[string][]byte
	removed map[string]bool
	usedBy  map[string]string // The worker of each used join token.
	created int

	// Authority.
	failSigning   int
	refuseRequest error
	signed        []string // The ID in each certificate, in order.

	// Proofs.
	tokens     map[string]proofOf
	statements map[string]proofOf
	broken     error // What every check fails with.
	unlisted   bool  // Whether the server lists no certificate.

	// Audit.
	issued    []string // The worker of each certificate that a lasting key got.
	refusals  []string // Each refused proof, with its route and rule.
	noRecords error    // What a record of an issue fails with.
	reissued  []worker.Reissued

	// Instances.
	unvouched error // What a vouching fails with.
	vouchings []string
	patches   worker.Patches
	module    worker.Workloads

	// limit is the server's time limit for a request and for its answer, or 0 for
	// the one that the programs have.
	limit time.Duration

	logs   *logBuffer
	seen   []string // Every answer: status line, headers and body.
	secret []string // What no answer and no log may have.
}

func sameKey(known, given crypto.PublicKey) bool {
	key, ok := known.(*ecdsa.PublicKey)

	return ok && key.Equal(given)
}

// proofOf is what a token or a statement stands for.
type proofOf struct {
	subject string
	key     crypto.PublicKey
	csr     [sha256.Size]byte
	until   time.Time
}

type logBuffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	count, _ := b.text.Write(p) // A buffer never fails.

	return count, nil
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.text.String()
}

func newStand(t *testing.T) *stand {
	t.Helper()

	world := new(stand)
	world.t, world.now, world.logs = t, time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC), new(logBuffer)
	world.workers, world.keys = map[string]workloads.WorkerRecord{}, map[string][]byte{}
	world.removed, world.usedBy = map[string]bool{}, map[string]string{}
	world.tokens, world.statements = map[string]proofOf{}, map[string]proofOf{}
	world.caKey = newKey()
	template := new(x509.Certificate)
	template.SerialNumber, template.Subject.CommonName = big.NewInt(1), "authority"
	template.NotBefore, template.NotAfter = world.now.Add(-time.Hour), world.now.Add(1000*time.Hour)
	template.IsCA, template.BasicConstraintsValid, template.KeyUsage = true, true, x509.KeyUsageCertSign

	der, err := x509.CreateCertificate(
		rand.Reader,
		template,
		template,
		&world.caKey.PublicKey,
		world.caKey,
	)
	must(t, err)

	world.caCert, err = x509.ParseCertificate(der)
	must(t, err)

	return world
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// newKey panics on a failure, which the check for nil values can follow.
func newKey() *ecdsa.PrivateKey {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil || key == nil {
		panic(fmt.Sprint("make a key: ", err))
	}

	return key
}

// Certificate implements worker.Proofs.
func (s *stand) Certificate(
	_ context.Context, chain []*x509.Certificate, now time.Time,
) (string, error) {
	if s.broken != nil {
		return "", s.broken
	}

	roots := x509.NewCertPool()
	roots.AddCert(s.caCert)

	options := new(x509.VerifyOptions)
	options.Roots, options.CurrentTime = roots, now
	options.KeyUsages = []x509.ExtKeyUsage{x509.ExtKeyUsageAny}

	_, err := chain[0].Verify(*options)
	if err != nil || len(chain[0].URIs) != 1 {
		return "", &worker.RefusalError{Rule: "chain", WorkerID: "", Serial: ""}
	}

	workerID, ok := strings.CutPrefix(chain[0].URIs[0].String(), trustDomain+"/worker/")
	if !ok {
		return "", worker.ErrProofRefused
	}

	if s.unlisted {
		return "", &worker.RefusalError{
			Rule: worker.RuleNotIssued, WorkerID: workerID, Serial: chain[0].SerialNumber.Text(16),
		}
	}

	return workerID, nil
}

// JoinToken implements worker.Proofs.
func (s *stand) JoinToken(_ context.Context, token string, now time.Time) (string, error) {
	if s.broken != nil {
		return "", s.broken
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	known, ok := s.tokens[token]
	if !ok || !now.Before(known.until) {
		return "", fmt.Errorf("%w: %s", worker.ErrProofRefused, token)
	}

	return known.subject, nil
}

// JoinStatement implements worker.Proofs.
func (s *stand) JoinStatement(
	_ context.Context, statement, tokenID string, key crypto.PublicKey, csr secrets.Bytes,
	now time.Time,
) error {
	if s.broken != nil {
		return s.broken
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	known, ok := s.statements[statement]
	if !ok || known.subject != tokenID || !now.Before(known.until) ||
		known.csr != sha256.Sum256(csr.Reveal()) ||
		!sameKey(known.key, key) {
		return fmt.Errorf("%w: %s", worker.ErrProofRefused, statement)
	}

	return nil
}

// Statement implements worker.Proofs.
func (s *stand) Statement(
	_ context.Context, statement string, csr secrets.Bytes, now time.Time,
	lastingKey func(string) (crypto.PublicKey, error),
) (string, error) {
	if s.broken != nil {
		return "", s.broken
	}

	s.mu.Lock()
	known, ok := s.statements[statement]
	s.mu.Unlock()

	if !ok || !now.Before(known.until) || known.csr != sha256.Sum256(csr.Reveal()) {
		return "", fmt.Errorf("%w: %s", worker.ErrProofRefused, statement)
	}

	key, err := lastingKey(known.subject)
	if err != nil {
		return "", err
	}

	if !sameKey(known.key, key) {
		return "", worker.ErrProofRefused
	}

	return known.subject, nil
}

// Join implements worker.Records.
func (s *stand) Join(_ context.Context, joining worker.Joining) (workloads.WorkerRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var none workloads.WorkerRecord

	if workerID, used := s.usedBy[joining.TokenID]; used {
		switch {
		case !bytes.Equal(s.keys[workerID], joining.LastingKey):
			return none, worker.ErrTokenUsed
		case s.removed[workerID]:
			return none, workloads.ErrRemoved
		default:
			return s.workers[workerID], nil
		}
	}

	for _, record := range s.workers {
		if record.Name == joining.Name {
			return none, workloads.ErrNameInUse
		}
	}

	s.created++

	var record workloads.WorkerRecord

	record.ID = fmt.Sprintf("worker_01j0000000000000000000000%d", s.created)
	record.Name, record.Version = joining.Name, joining.Version
	record.OS, record.Architecture, record.Hypervisor = joining.OS, joining.Architecture, joining.Hypervisor
	s.workers[record.ID], s.keys[record.ID] = record, joining.LastingKey
	s.usedBy[joining.TokenID] = record.ID

	return record, nil
}

// Worker implements worker.Records.
func (s *stand) Worker(_ context.Context, workerID string) (workloads.WorkerRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, ok := s.workers[workerID]

	switch {
	case s.removed[workerID]:
		return record, workloads.ErrRemoved
	case !ok:
		return record, workloads.ErrWorkerNotFound
	default:
		return record, nil
	}
}

// LastingKey implements worker.Records, also for a removed worker.
func (s *stand) LastingKey(_ context.Context, workerID string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	key, ok := s.keys[workerID]
	if !ok {
		return nil, workloads.ErrWorkerNotFound
	}

	return key, nil
}

// Issued implements worker.Audit.
func (s *stand) Issued(
	_ context.Context, workerID string, _ *x509.Certificate, address string,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.noRecords != nil {
		return s.noRecords
	}

	s.issued = append(s.issued, workerID+" "+address)

	return nil
}

// Refused implements worker.Audit.
func (s *stand) Refused(
	_ context.Context, route, address string, refusal worker.RefusalError,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.refusals = append(s.refusals, route+" "+refusal.Rule+" "+address)

	return s.noRecords
}

// WorkerCertificate implements worker.Authority.
func (s *stand) WorkerCertificate(
	_ context.Context, workerID string, request secrets.Bytes,
) (*x509.Certificate, error) {
	s.mu.Lock()

	failure := s.refuseRequest

	if s.failSigning > 0 {
		s.failSigning--
		failure = errBroken
	}

	if failure != nil {
		s.mu.Unlock()

		return nil, failure
	}

	s.signed = append(s.signed, workerID)
	s.mu.Unlock()

	block, _ := pem.Decode(request.Reveal())
	if block == nil {
		return nil, identity.ErrRequest
	}

	parsed, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, identity.ErrRequest
	}

	certificate, err := x509.ParseCertificate(s.certificate("/worker/"+workerID, parsed.PublicKey))
	if err != nil {
		return nil, fmt.Errorf("read the signed certificate: %w", err)
	}

	return certificate, nil
}

// Vouch implements worker.Instances.
func (s *stand) Vouch(
	_ context.Context, workerID string, run int64, instanceID string,
) (workloads.Vouched, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.unvouched != nil {
		return workloads.Vouched{}, s.unvouched
	}

	s.vouchings = append(s.vouchings, fmt.Sprintf("%s %d %s", workerID, run, instanceID))

	return workloads.Vouched{WorkloadID: "workload_of_the_stand", Number: 3}, nil
}

// WorkloadToken implements worker.Authority.
func (s *stand) WorkloadToken(
	_ context.Context, wanted identity.WorkloadToken,
) (identity.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	value := fmt.Sprintf("token.%s.%d.%s.%d", wanted.WorkloadID, wanted.Instance, wanted.Audience,
		wanted.VouchedAt.Unix())

	return identity.Token{
		Value: secrets.NewBytes([]byte(value)), ID: "jti-of-the-stand",
		ExpiresAt: wanted.VouchedAt.Add(identity.WorkloadAPITokenLifetime),
	}, nil
}

// Reissued implements worker.Audit.
func (s *stand) Reissued(_ context.Context, token worker.Reissued) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.noRecords != nil {
		return s.noRecords
	}

	s.reissued = append(s.reissued, token)

	return nil
}

// TrustBundle implements worker.Authority.
func (s *stand) TrustBundle(context.Context) ([]byte, error) { return []byte(bundleText), nil }

func (s *stand) clock() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.now
}

func (s *stand) advance(by time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.now = s.now.Add(by)
}

// certificate signs a certificate with an ID below the trust domain, for an hour.
func (s *stand) certificate(path string, key crypto.PublicKey) []byte {
	s.t.Helper()

	spiffeID, err := url.Parse(trustDomain + path)
	must(s.t, err)

	now := s.clock()
	template := new(x509.Certificate)
	template.SerialNumber, template.URIs = big.NewInt(2), []*url.URL{spiffeID}
	template.NotBefore, template.NotAfter = now.Add(-time.Minute), now.Add(time.Hour)
	template.KeyUsage = x509.KeyUsageDigitalSignature
	template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}

	der, err := x509.CreateCertificate(rand.Reader, template, s.caCert, key, s.caKey)
	must(s.t, err)

	return der
}

// identity is a certificate with its key, for a client.
func (s *stand) identity(path string) *tls.Certificate {
	s.t.Helper()

	key := newKey()

	identity := new(tls.Certificate)
	identity.Certificate, identity.PrivateKey = [][]byte{s.certificate(path, &key.PublicKey)}, key

	return identity
}

// deps are the dependencies of the routes to join.
func (s *stand) deps() *worker.Join {
	return &worker.Join{
		Records: s, Authority: s, Proofs: s, Audit: s, Now: s.clock, Version: serverVer,
		Instances: s, WorkloadAPIOrigin: supervisorsOrigin, VouchClock: s.clock,
	}
}

// handler has the routes of these dependencies, with what says who calls them: the
// handler's own check for the routes to join, and anybody otherwise.
func (s *stand) handler(deps worker.Deps) (*http.ServeMux, httpserver.Options) {
	s.t.Helper()

	handler, err := worker.NewHandler(deps)
	if err != nil || handler == nil {
		s.t.Fatal(err)

		return nil, httpserver.Options{}
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	var options httpserver.Options

	options.Caller = handler.Caller
	if deps.Join == nil {
		options.Caller = func(*http.Request) (httpserver.Caller, error) {
			var anybody httpserver.Caller

			return anybody, nil
		}
	}

	return mux, options
}

// listener is a running worker API.
type listener struct {
	URL   string
	roots *x509.CertPool // Of the server's certificate.
}

// serve starts the worker API over TLS, with the server of the programs. It asks
// for a client's certificate and leaves its check to the handler.
func (s *stand) serve(join *worker.Join) *listener {
	s.t.Helper()

	patches := s.patches
	if patches == nil {
		patches = unused{Workloads: nil, Patches: nil}
	}

	module := s.module
	if module == nil {
		module = unused{Workloads: nil, Patches: nil}
	}

	mux, options := s.handler(worker.Deps{
		Workloads: module,
		Patches:   patches,
		Log:       slog.New(slog.NewTextHandler(s.logs, nil)),
		Join:      join,
	})
	options.BodyLimits = worker.Limits()
	options.ReadTimeout, options.WriteTimeout = s.limit, s.limit

	key := newKey()
	template := new(x509.Certificate)
	template.SerialNumber, template.IPAddresses = big.NewInt(1), []net.IP{net.IPv4(127, 0, 0, 1)}
	template.NotBefore = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	template.NotAfter = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	must(s.t, err)

	certificate, err := x509.ParseCertificate(der)
	must(s.t, err)

	roots := x509.NewCertPool()
	roots.AddCert(certificate)

	var own tls.Certificate

	own.Certificate, own.PrivateKey = [][]byte{der}, key

	options.TLS = new(tls.Config)
	options.TLS.MinVersion = tls.VersionTLS13
	options.TLS.ClientAuth = tls.RequestClientCert
	options.TLS.Certificates = []tls.Certificate{own}
	options.Addresses = []string{"127.0.0.1:0"}

	return &listener{URL: "https://" + run(s.t, mux, options, s.logs), roots: roots}
}

// run runs the server of the programs on mux, which logs to logs, and returns its
// address.
func run(
	t *testing.T, mux *http.ServeMux, options httpserver.Options, logs *logBuffer,
) string {
	t.Helper()

	server := httpserver.New(slog.New(slog.NewTextHandler(logs, nil)), mux, options)
	must(t, server.Start(t.Context()))

	done := make(chan error, 1)

	go func() { done <- server.Run(t.Context()) }()

	t.Cleanup(func() {
		err := <-done
		if err != nil {
			t.Error(err)
		}
	})

	listening := regexp.MustCompile(`address=(127\.0\.0\.1:\d+)`)

	var found []string

	for deadline := time.After(10 * time.Second); len(found) < 2; {
		select {
		case <-deadline:
			t.Fatal("the server doesn't listen")
		case <-time.After(10 * time.Millisecond):
			found = listening.FindStringSubmatch(logs.String())
		}
	}

	return found[1]
}

// client keeps one connection open, with the certificate if it isn't nil.
func client(t *testing.T, server *listener, identity *tls.Certificate) *http.Client {
	t.Helper()

	transport := new(http.Transport)
	transport.ForceAttemptHTTP2 = true
	transport.TLSClientConfig = new(tls.Config)
	transport.TLSClientConfig.MinVersion = tls.VersionTLS13
	transport.TLSClientConfig.RootCAs = server.roots

	if identity != nil {
		transport.TLSClientConfig.Certificates = []tls.Certificate{*identity}
	}

	t.Cleanup(transport.CloseIdleConnections)

	using := new(http.Client)
	using.Transport = transport

	return using
}

type answer struct {
	status int
	code   string
	header http.Header
	body   []byte
	reused bool // Whether the request went over a connection that was open.
}

// send sends one request, and notes the answer for the search for secrets.
func (s *stand) send(
	using *http.Client, method, address string, body any, authorization ...string,
) answer {
	s.t.Helper()

	var content []byte

	switch body := body.(type) {
	case nil:
	case []byte:
		content = body
	default:
		var err error

		content, err = json.Marshal(body)
		must(s.t, err)
	}

	var got answer

	trace := new(httptrace.ClientTrace)
	trace.GotConn = func(info httptrace.GotConnInfo) { got.reused = info.Reused }
	ctx := httptrace.WithClientTrace(s.t.Context(), trace)

	request, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(content))
	if err != nil || request == nil {
		s.t.Fatal(err)

		return got
	}

	request.Header.Set("Content-Type", contentTypeFor(method))

	for _, value := range authorization {
		request.Header.Add("Authorization", value)
	}

	response, err := using.Do(request)
	if err != nil || response == nil {
		s.t.Fatal(err)

		return got
	}

	defer func() { _ = response.Body.Close() }()

	got.body, err = io.ReadAll(response.Body)
	must(s.t, err)

	var problem struct {
		Code string `json:"code"`
	}

	_ = json.Unmarshal(got.body, &problem) // An answer that succeeds has no code.

	got.status, got.header, got.code = response.StatusCode, response.Header, problem.Code
	s.seen = append(s.seen, fmt.Sprintf("%d %v %s", got.status, got.header, got.body))

	return got
}

func (a answer) String() string { return fmt.Sprintf("%d %s", a.status, a.code) }

func contentTypeFor(method string) string {
	if method == http.MethodPut {
		return "application/octet-stream"
	}

	return "application/json"
}

// request is a certificate request with its PEM, and the names that it asks for.
type request struct {
	text string
	der  []byte
}

func (s *stand) request(names ...string) request {
	s.t.Helper()

	template := new(x509.CertificateRequest)
	template.Subject.CommonName = "anything"

	for _, name := range names {
		claimed, err := url.Parse(name)
		must(s.t, err)

		template.URIs = append(template.URIs, claimed)
	}

	der, err := x509.CreateCertificateRequest(rand.Reader, template, newKey())
	must(s.t, err)

	text := string(
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Headers: nil, Bytes: der}),
	)
	s.secret = append(s.secret, strings.Split(text, "\n")[1])

	return request{text: text, der: der}
}

// lasting is a worker's lasting key.
type lasting struct {
	public crypto.PublicKey
	der    []byte
	text   string
}

func (s *stand) lasting() lasting {
	s.t.Helper()

	key := newKey()
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	must(s.t, err)

	return lasting{
		public: &key.PublicKey, der: der,
		text: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Headers: nil, Bytes: der})),
	}
}

// joinToken makes a token with the ID joinID, which ends after five minutes.
func (s *stand) joinToken() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	token := fmt.Sprintf("head.join-token-%d.signature", len(s.tokens))
	s.tokens[token] = proofOf{
		subject: joinID, key: nil, csr: [sha256.Size]byte{}, until: s.now.Add(5 * time.Minute),
	}
	s.secret = append(s.secret, token)

	return token
}

func (s *stand) statement(subject string, key lasting, csr request) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	text := fmt.Sprintf("head.statement-%d.signature", len(s.statements))
	s.statements[text] = proofOf{
		subject: subject,
		key:     key.public,
		csr:     sha256.Sum256([]byte(csr.text)),
		until:   s.now.Add(10 * time.Minute),
	}
	s.secret = append(s.secret, text)

	return text
}

// joinBody is a join of a worker with this name.
func joinBody(name string, key lasting, csr request, statement string) api.JoinRequest {
	return api.JoinRequest{
		Name: name, LastingKey: key.text, CertificateRequest: csr.text, Statement: statement,
		Version: serverVer,
		Labels:  api.WorkerReportLabels{Os: "linux", Architecture: "amd64", Hypervisor: "kvm"},
	}
}

// known puts a worker into the records, and returns its lasting key.
func (s *stand) known(workerID string) lasting {
	key := s.lasting()

	var record workloads.WorkerRecord

	record.ID, record.Name, record.Version = workerID, "old", serverVer
	s.workers[workerID], s.keys[workerID] = record, key.der

	return key
}

// signedID reads the ID in the first certificate of an answer.
func signedID(t *testing.T, body []byte) string {
	t.Helper()

	var signed api.RenewalAnswer

	must(t, json.Unmarshal(body, &signed))

	block, _ := pem.Decode([]byte(signed.Certificate))
	if block == nil {
		t.Fatalf("no certificate in %s", body)
	}

	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil || certificate == nil {
		t.Fatal(err)

		return ""
	}

	ids := make([]string, 0, len(certificate.URIs))
	for _, spiffeID := range certificate.URIs {
		ids = append(ids, strings.TrimPrefix(spiffeID.String(), trustDomain))
	}

	return strings.Join(slices.Sorted(slices.Values(ids)), " ")
}

// noSecrets fails if an answer or the log has a token, a statement or a
// certificate request.
func (s *stand) noSecrets() {
	s.t.Helper()

	said := strings.Join(s.seen, "\n") + "\n" + s.logs.String()

	for _, secret := range s.secret {
		if strings.Contains(said, secret) {
			s.t.Errorf("an answer or the log has %q", secret)
		}
	}
}

// renewal is the body of a renewal for this certificate request.
func renewal(csr string) api.RenewalRequest {
	return api.RenewalRequest{CertificateRequest: csr}
}
