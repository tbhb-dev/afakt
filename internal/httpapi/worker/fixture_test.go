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
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/worker"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	api "go.tbhb.dev/afakt/sdk/go/worker"
)

const (
	trustDomain = "spiffe://test.example.com"
	bundleText  = `{"keys":[],"spiffe_sequence":1}`
	serverVer   = "1.2.3"
	// The worker that was there before each test.
	oldWorker = "worker_01jzzzzzzzzzzzzzzzzzzzzzzz"
)

var errBroken = errors.New("the stand-in is broken")

// unused stands in for the module of workloads, which no route here calls.
type unused struct{ worker.Workloads }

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
	failSigning int
	signed      []string // The ID in each certificate, in order.

	// Proofs.
	tokens     map[string]proofOf
	statements map[string]proofOf
	broken     error // What every check fails with.

	logs   *logBuffer
	seen   []string // Every answer: status line, headers and body.
	secret []string // What no answer and no log may have.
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

	return b.text.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.text.String()
}

func newStand(t *testing.T) *stand {
	t.Helper()

	s := &stand{
		t: t, now: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC),
		workers: map[string]workloads.WorkerRecord{}, keys: map[string][]byte{},
		removed: map[string]bool{}, usedBy: map[string]string{},
		tokens: map[string]proofOf{}, statements: map[string]proofOf{}, logs: &logBuffer{},
	}
	s.caKey = newKey()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "authority"},
		NotBefore: s.now.Add(-time.Hour), NotAfter: s.now.Add(1000 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &s.caKey.PublicKey, s.caKey)
	must(t, err)

	s.caCert, err = x509.ParseCertificate(der)
	must(t, err)

	return s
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

	id, err := url.Parse(trustDomain + path)
	must(s.t, err)

	now := s.clock()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(2), NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour),
		URIs: []*url.URL{id}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}

	der, err := x509.CreateCertificate(rand.Reader, template, s.caCert, key, s.caKey)
	must(s.t, err)

	return der
}

// identity is a certificate with its key, for a client.
func (s *stand) identity(path string) *tls.Certificate {
	s.t.Helper()

	key := newKey()

	return &tls.Certificate{Certificate: [][]byte{s.certificate(path, &key.PublicKey)}, PrivateKey: key}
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

	_, err := chain[0].Verify(x509.VerifyOptions{
		Roots: roots, CurrentTime: now, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
	})
	if err != nil || len(chain[0].URIs) != 1 {
		return "", worker.ErrProofRefused
	}

	id, ok := strings.CutPrefix(chain[0].URIs[0].String(), trustDomain+"/worker/")
	if !ok {
		return "", worker.ErrProofRefused
	}

	return id, nil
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
	_ context.Context, statement, tokenID string, key crypto.PublicKey, csr []byte, now time.Time,
) error {
	if s.broken != nil {
		return s.broken
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	known, ok := s.statements[statement]
	if !ok || known.subject != tokenID || !now.Before(known.until) || known.csr != sha256.Sum256(csr) ||
		!known.key.(*ecdsa.PublicKey).Equal(key) {
		return fmt.Errorf("%w: %s", worker.ErrProofRefused, statement)
	}

	return nil
}

// Statement implements worker.Proofs.
func (s *stand) Statement(
	_ context.Context, statement string, csr []byte, now time.Time,
	lastingKey func(string) (crypto.PublicKey, error),
) (string, error) {
	if s.broken != nil {
		return "", s.broken
	}

	s.mu.Lock()
	known, ok := s.statements[statement]
	s.mu.Unlock()

	if !ok || !now.Before(known.until) || known.csr != sha256.Sum256(csr) {
		return "", fmt.Errorf("%w: %s", worker.ErrProofRefused, statement)
	}

	key, err := lastingKey(known.subject)
	if err != nil {
		return "", err
	}

	if !known.key.(*ecdsa.PublicKey).Equal(key) {
		return "", worker.ErrProofRefused
	}

	return known.subject, nil
}

// Join implements worker.Records.
func (s *stand) Join(_ context.Context, joining worker.Joining) (workloads.WorkerRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var none workloads.WorkerRecord

	if id, used := s.usedBy[joining.TokenID]; used {
		switch {
		case !bytes.Equal(s.keys[id], joining.LastingKey):
			return none, worker.ErrTokenUsed
		case s.removed[id]:
			return none, workloads.ErrRemoved
		default:
			return s.workers[id], nil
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
func (s *stand) Worker(_ context.Context, id string) (workloads.WorkerRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, ok := s.workers[id]

	switch {
	case s.removed[id]:
		return record, workloads.ErrRemoved
	case !ok:
		return record, workloads.ErrWorkerNotFound
	default:
		return record, nil
	}
}

// LastingKey implements worker.Records.
func (s *stand) LastingKey(ctx context.Context, id string) ([]byte, error) {
	_, err := s.Worker(ctx, id)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return s.keys[id], nil
}

// WorkerCertificate implements worker.Authority.
func (s *stand) WorkerCertificate(
	_ context.Context, workerID string, key crypto.PublicKey,
) ([][]byte, error) {
	s.mu.Lock()

	if s.failSigning > 0 {
		s.failSigning--
		s.mu.Unlock()

		return nil, errBroken
	}

	s.signed = append(s.signed, workerID)
	s.mu.Unlock()

	return [][]byte{s.certificate("/worker/"+workerID, key)}, nil
}

// TrustBundle implements worker.Authority.
func (s *stand) TrustBundle(context.Context) ([]byte, error) { return []byte(bundleText), nil }

// deps are the dependencies of the routes to join.
func (s *stand) deps() *worker.Join {
	return &worker.Join{Records: s, Authority: s, Proofs: s, Now: s.clock, Version: serverVer}
}

// mux has the routes of a handler with these dependencies.
func (s *stand) mux(deps worker.Deps) *http.ServeMux {
	s.t.Helper()

	handler, err := worker.NewHandler(deps)
	if err != nil || handler == nil {
		s.t.Fatal(err)

		return nil
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	return mux
}

// serve starts the worker API over TLS. It asks for a client's certificate and
// leaves its check to the handler.
func (s *stand) serve(join *worker.Join) *httptest.Server {
	s.t.Helper()

	server := httptest.NewUnstartedServer(s.mux(worker.Deps{
		Workloads: unused{}, Log: slog.New(slog.NewTextHandler(s.logs, nil)), Join: join,
	}))
	server.TLS = &tls.Config{
		ClientAuth: tls.RequestClientCert, MinVersion: tls.VersionTLS13, SessionTicketsDisabled: true,
	}
	server.StartTLS()
	s.t.Cleanup(server.Close)

	return server
}

// client keeps one connection open, with the certificate if it isn't nil.
func client(t *testing.T, server *httptest.Server, identity *tls.Certificate) *http.Client {
	t.Helper()

	transport, ok := server.Client().Transport.(*http.Transport)
	if !ok {
		t.Fatal("the test server's client has another transport")
	}

	transport = transport.Clone()
	if identity != nil {
		transport.TLSClientConfig.Certificates = []tls.Certificate{*identity}
	}

	t.Cleanup(transport.CloseIdleConnections)

	return &http.Client{Transport: transport}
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

	ctx := httptrace.WithClientTrace(s.t.Context(), &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) { got.reused = info.Reused },
	})
	request, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(content))
	if err != nil || request == nil {
		s.t.Fatal(err)

		return got
	}

	request.Header.Set("Content-Type", "application/json")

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

// request is a certificate request with its PEM, and the names that it asks for.
type request struct {
	text string
	der  []byte
}

func (s *stand) request(names ...string) request {
	s.t.Helper()

	template := &x509.CertificateRequest{Subject: pkix.Name{CommonName: "anything"}}

	for _, name := range names {
		id, err := url.Parse(name)
		must(s.t, err)

		template.URIs = append(template.URIs, id)
	}

	der, err := x509.CreateCertificateRequest(rand.Reader, template, newKey())
	must(s.t, err)

	text := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))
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
		text: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})),
	}
}

// joinToken makes a token with an ID, which ends after five minutes.
func (s *stand) joinToken(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	token := fmt.Sprintf("head.join-token-%d.signature", len(s.tokens))
	s.tokens[token] = proofOf{subject: id, until: s.now.Add(5 * time.Minute)}
	s.secret = append(s.secret, token)

	return token
}

func (s *stand) statement(subject string, key lasting, csr request) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	text := fmt.Sprintf("head.statement-%d.signature", len(s.statements))
	s.statements[text] = proofOf{
		subject: subject, key: key.public, csr: sha256.Sum256(csr.der), until: s.now.Add(10 * time.Minute),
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
func (s *stand) known(id string) lasting {
	key := s.lasting()

	var record workloads.WorkerRecord

	record.ID, record.Name, record.Version = id, "old", serverVer
	s.workers[id], s.keys[id] = record, key.der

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
	for _, id := range certificate.URIs {
		ids = append(ids, strings.TrimPrefix(id.String(), trustDomain))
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
