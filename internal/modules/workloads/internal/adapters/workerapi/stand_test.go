// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A stand-in for the server of the worker API, with the real TLS settings and
// checks of the server's side. It keeps no more than the tests need.

package workerapi_test

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json/v2"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
	"go.tbhb.dev/afakt/sdk/go/common"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

const (
	domainName = "prod.example.com"
	tokenName  = "made-up-token"

	joinPath, renewPath, whoamiPath = "/v1/join", "/v1/token", "/v1/whoami"
)

// issuer signs certificates for keys that others have.
type issuer struct {
	certificate *x509.Certificate
	key         *ecdsa.PrivateKey
	serial      atomic.Int64
}

func newKeyPair(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	return key
}

func newIssuer(t *testing.T) *issuer {
	t.Helper()

	made := &issuer{certificate: nil, key: newKeyPair(t), serial: atomic.Int64{}}
	template := new(x509.Certificate)
	template.SerialNumber = big.NewInt(made.serial.Add(1))
	template.NotBefore = time.Now().Add(-48 * time.Hour)
	template.NotAfter = time.Now().Add(20 * 365 * 24 * time.Hour)
	template.IsCA, template.BasicConstraintsValid = true, true
	template.KeyUsage = x509.KeyUsageCertSign

	uri, err := url.Parse("spiffe://" + domainName)
	if err != nil {
		t.Fatal(err)
	}

	template.URIs = []*url.URL{uri}
	made.certificate = parsed(t, template, template, made.key.Public(), made.key)

	return made
}

func parsed(
	t *testing.T, template, parent *x509.Certificate, public crypto.PublicKey, key crypto.Signer,
) *x509.Certificate {
	t.Helper()

	der, err := x509.CreateCertificate(rand.Reader, template, parent, public, key)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return certificate
}

// issue signs a certificate with this ID, or with none and the name localhost.
func (i *issuer) issue(
	t *testing.T, holder string, public crypto.PublicKey, from, until time.Time,
) *x509.Certificate {
	t.Helper()

	template := new(x509.Certificate)
	template.SerialNumber = big.NewInt(i.serial.Add(1))
	template.NotBefore, template.NotAfter = from, until
	template.BasicConstraintsValid = true
	template.KeyUsage = x509.KeyUsageDigitalSignature
	template.ExtKeyUsage = []x509.ExtKeyUsage{
		x509.ExtKeyUsageServerAuth,
		x509.ExtKeyUsageClientAuth,
	}

	if holder == "" {
		template.DNSNames, template.IPAddresses = []string{
			"localhost",
		}, []net.IP{
			net.IPv4(127, 0, 0, 1),
		}
	} else {
		uri, err := url.Parse(holder)
		if err != nil {
			t.Fatal(err)
		}

		template.URIs = []*url.URL{uri}
	}

	return parsed(t, template, i.certificate, public, i.key)
}

func (i *issuer) bundle(t *testing.T, sequence uint64) []byte {
	t.Helper()

	domain, err := spiffe.ParseTrustDomain(domainName)
	if err != nil {
		t.Fatal(err)
	}

	bundle, err := spiffe.NewBundle(domain, sequence, i.certificate)
	if err != nil {
		t.Fatal(err)
	}

	text, err := bundle.Marshal()
	if err != nil {
		t.Fatal(err)
	}

	return text
}

// seen is a request that reached the server.
type seen struct {
	path, proof, certificate string // The certificate's serial, or "".
	connection               string
}

// stand is the server.
type stand struct {
	t       *testing.T
	ca      *issuer
	tokens  *spiffetest.Authority
	domain  spiffe.TrustDomain
	address string
	// ahead moves the clock of the server, and of the worker, which shares it.
	ahead atomic.Int64
	// rejects refuses each worker's certificate at the handshake.
	rejects atomic.Bool

	mu       sync.Mutex
	workers  map[string]string // The worker's ID by its lasting key in PEM.
	keys     map[string]crypto.PublicKey
	names    map[string]string // The worker's ID by its name.
	used     map[string]string // The lasting key that used a token.
	removed  map[string]bool
	requests []seen
	// faults changes the answer to a path, after the server has done its work. It
	// returns false once it has had its say.
	faults   map[string][]fault
	sequence uint64
	secrets  []string // What the server has received that no text may have.
	conns    []net.Conn
	// ends has a channel for each client's address, which closes with its connection.
	ends map[string]chan struct{}
}

// must panics at an error of writing an answer, which ends that request.
func must(err error) {
	if err != nil {
		panic(http.ErrAbortHandler)
	}
}

// fault answers in the server's place.
type fault func(writer http.ResponseWriter, request *http.Request)

// lose drops the answer, after the server has done what the request asks.
func lose(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }

// answers gives a problem of this status and code.
func answers(status int, code string) fault {
	return func(writer http.ResponseWriter, request *http.Request) {
		refuse(writer, request, status, code)
	}
}

// refuse answers with a problem whose text repeats the request's proof, so that
// a client that copies it can be caught.
func refuse(writer http.ResponseWriter, request *http.Request, status int, code string) {
	var problem common.Error

	problem.Code, problem.Status, problem.Title = code, status, http.StatusText(status)
	problem.Detail = "you sent " + request.Header.Get("Authorization")

	writer.Header().Set("Content-Type", "application/problem+json")
	writer.WriteHeader(status)
	must(json.MarshalWrite(writer, problem))
}

func newStand(t *testing.T) *stand {
	t.Helper()

	domain, err := spiffe.ParseTrustDomain(domainName)
	if err != nil {
		t.Fatal(err)
	}

	return &stand{
		t:        t,
		ca:       newIssuer(t),
		tokens:   spiffetest.NewAuthority(t, domainName),
		domain:   domain,
		address:  "https://127.0.0.1:1",
		ahead:    atomic.Int64{},
		rejects:  atomic.Bool{},
		mu:       sync.Mutex{},
		workers:  map[string]string{},
		keys:     map[string]crypto.PublicKey{},
		names:    map[string]string{},
		used:     map[string]string{},
		removed:  map[string]bool{},
		requests: nil,
		faults:   map[string][]fault{},
		sequence: 1,
		secrets:  nil,
		conns:    nil,
		ends:     map[string]chan struct{}{},
	}
}

// now is the wall clock.
func (s *stand) now() time.Time { return time.Now().Add(time.Duration(s.ahead.Load())) }

// sleep moves the wall clock on, while every timer stands still.
func (s *stand) sleep(by time.Duration) { s.ahead.Add(int64(by)) }

type kept struct {
	net.Listener

	s *stand
}

func (k kept) Accept() (net.Conn, error) {
	conn, err := k.Listener.Accept()
	if err == nil {
		k.s.mu.Lock()
		k.s.conns = append(k.s.conns, conn)
		k.s.mu.Unlock()
	}

	return conn, err
}

// follow keeps track of which connections have ended.
func (s *stand) follow(conn net.Conn, state http.ConnState) {
	s.mu.Lock()
	defer s.mu.Unlock()

	address := conn.RemoteAddr().String()

	if state == http.StateNew {
		s.ends[address] = make(chan struct{})
	}

	if state == http.StateClosed {
		close(s.ends[address])
	}
}

// gone waits for the end of the connection from an address, well before the
// client would close it for being idle.
func (s *stand) gone(address string) {
	s.t.Helper()

	s.mu.Lock()
	ended := s.ends[address]
	s.mu.Unlock()

	select {
	case <-ended:
	case <-time.After(30 * time.Second):
		s.t.Error("the connection stays")
	}
}

// cut closes every connection without a word of TLS.
func (s *stand) cut() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, conn := range s.conns {
		_ = conn.Close()
	}
}

func listen(t *testing.T) net.Listener {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return listener
}

// serverLeaf is the server's certificate, valid by the real clock of TLS and by
// the moved one.
func (s *stand) serverLeaf() (*tls.Certificate, error) {
	key := newKeyPair(s.t)
	leaf := s.ca.issue(s.t, spiffe.ServerID(s.domain).String(), key.Public(),
		time.Now().Add(-10*time.Minute), s.now().Add(time.Hour))

	return tlsCertificate(leaf, key), nil
}

func tlsCertificate(leaf *x509.Certificate, key crypto.PrivateKey) *tls.Certificate {
	certificate := new(tls.Certificate)
	certificate.Certificate, certificate.PrivateKey = [][]byte{leaf.Raw}, key
	certificate.Leaf = leaf

	return certificate
}

// trust is what the server checks a worker's certificate with.
func (s *stand) trust() spiffe.Bundle {
	bundle, err := spiffe.NewBundle(s.domain, 1, s.ca.certificate)
	if err != nil {
		s.t.Error(err)
	}

	return bundle
}

// start serves the stand on a port of its own.
func start(t *testing.T) *stand {
	t.Helper()

	made := newStand(t)
	listener := listen(t)
	made.address = "https://" + listener.Addr().String()

	protocols := new(http.Protocols)
	protocols.SetHTTP2(true)

	server := new(http.Server)
	server.Handler, server.Protocols = http.HandlerFunc(made.serve), protocols
	server.TLSConfig = spiffe.WorkerAPIConfig(made.trust, made.serverLeaf)
	check := server.TLSConfig.VerifyConnection
	server.TLSConfig.VerifyConnection = func(state tls.ConnectionState) error {
		if made.rejects.Load() && len(state.PeerCertificates) > 0 {
			return io.ErrUnexpectedEOF
		}

		return check(state)
	}
	server.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	server.ReadHeaderTimeout = time.Minute
	server.ConnState = made.follow

	go func() { _ = server.ServeTLS(kept{listener, made}, "", "") }()

	t.Cleanup(func() { _ = server.Close() })

	return made
}

// invitation returns a string that joins a worker with a new token of this name.
func (s *stand) invitation(name string) workloads.CredentialToken {
	s.t.Helper()

	return invitationTo(s.t, s.address, s.ca.bundle(s.t, s.sequence),
		s.tokens.JoinToken(s.t, name))
}

func invitationTo(
	t *testing.T, address string, bundle []byte, token spiffe.Secret,
) workloads.CredentialToken {
	t.Helper()

	text, err := joinstring.JoinString{
		Address: address, TrustDomain: domainName, TrustBundle: bundle,
		JoinToken: token,
	}.Encode(workloads.WorkerJoinPrefix)
	if err != nil {
		t.Fatal(err)
	}

	return workloads.NewCredentialToken(text)
}

// count returns how many requests of a path arrived.
func (s *stand) count(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	total := 0

	for _, request := range s.requests {
		if request.path == path {
			total++
		}
	}

	return total
}

func (s *stand) all() []seen {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.requests)
}

func (s *stand) fail(path string, with ...fault) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.faults[path] = with
}

func (s *stand) nextFault(path string) fault {
	s.mu.Lock()
	defer s.mu.Unlock()

	waiting := s.faults[path]
	if len(waiting) == 0 {
		return nil
	}

	s.faults[path] = waiting[1:]

	return waiting[0]
}

// remove removes each worker.
func (s *stand) remove() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, holder := range s.workers {
		s.removed[holder] = true
	}
}

// registered returns the workers and the lasting keys that the server has.
func (s *stand) registered() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return maps.Clone(s.workers)
}

func (s *stand) serve(writer http.ResponseWriter, request *http.Request) {
	got := seen{
		path: request.URL.Path, proof: request.Header.Get("Authorization"),
		certificate: "", connection: request.RemoteAddr,
	}
	if len(request.TLS.PeerCertificates) > 0 {
		got.certificate = request.TLS.PeerCertificates[0].SerialNumber.String()
	}

	s.mu.Lock()
	s.requests = append(s.requests, got)

	if got.proof != "" {
		s.secrets = append(s.secrets, strings.TrimPrefix(got.proof, "Bearer "))
	}
	s.mu.Unlock()

	switch request.URL.Path {
	case joinPath:
		s.join(writer, request)
	case renewPath:
		s.renew(writer, request)
	default:
		s.proven(writer, request)
	}
}

// answer writes what the server has done, unless a fault takes its place.
func (s *stand) answer(writer http.ResponseWriter, request *http.Request, status int, body any) {
	if instead := s.nextFault(request.URL.Path); instead != nil {
		instead(writer, request)

		return
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	must(json.MarshalWrite(writer, body))
}

func publicKeyOf(text string) (crypto.PublicKey, error) {
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return nil, fmt.Errorf("no block: %w", io.ErrUnexpectedEOF)
	}

	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("no key: %w", err)
	}

	return key, nil
}

// certify signs a certificate for the worker and the request, in PEM.
func (s *stand) certify(holder, request string) (string, error) {
	block, _ := pem.Decode([]byte(request))
	if block == nil {
		return "", fmt.Errorf("no block: %w", io.ErrUnexpectedEOF)
	}

	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err == nil {
		err = csr.CheckSignature()
	}

	if err != nil {
		return "", fmt.Errorf("a wrong request: %w", err)
	}

	worker, err := spiffe.WorkerID(s.domain, holder)
	if err != nil {
		return "", err
	}

	leaf := s.ca.issue(s.t, worker.String(), csr.PublicKey,
		time.Now().Add(-10*time.Minute), s.now().Add(time.Hour))

	certificate := new(pem.Block)
	certificate.Type, certificate.Bytes = "CERTIFICATE", leaf.Raw

	return string(pem.EncodeToMemory(certificate)), nil
}

func (s *stand) join(writer http.ResponseWriter, request *http.Request) {
	var body worker.JoinRequest

	err := json.UnmarshalRead(request.Body, &body)

	token, tokenErr := spiffe.CheckJoinToken(
		spiffe.NewSecret(request.Header.Get("Authorization")), s.domain, s.tokens.TokenKeys(),
	)

	lasting, keyErr := publicKeyOf(body.LastingKey)

	if err != nil || tokenErr != nil || keyErr != nil {
		refuse(writer, request, http.StatusUnauthorized, "InvalidToken")

		return
	}

	err = spiffe.CheckJoinStatement(spiffe.NewSecret(body.Statement), token, lasting,
		spiffe.NewSecret(body.CertificateRequest), s.now())
	if err != nil {
		refuse(writer, request, http.StatusUnauthorized, "InvalidStatement")

		return
	}

	holder, code := s.take(token.Subject.Part(), body, lasting)
	if code != "" {
		status := http.StatusUnauthorized
		if code == "NameInUse" {
			status = http.StatusConflict
		}

		refuse(writer, request, status, code)

		return
	}

	certificate, err := s.certify(holder, body.CertificateRequest)
	if err != nil {
		refuse(writer, request, http.StatusBadRequest, "InvalidRequest")

		return
	}

	var answer worker.JoinAnswer

	answer.Certificate, answer.TrustBundle = certificate, s.ca.bundle(s.t, s.sequence)
	answer.Worker.Id, answer.Worker.Name = holder, body.Name

	s.answer(writer, request, http.StatusCreated, answer)
}

// take uses the token up and finds or creates the worker of the lasting key.
func (s *stand) take(token string, body worker.JoinRequest, lasting crypto.PublicKey) (
	string, string,
) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.secrets = append(s.secrets, body.CertificateRequest, body.Statement)

	if by, used := s.used[token]; used && by != body.LastingKey {
		return "", "WorkerTokenUsed"
	}

	holder, known := s.workers[body.LastingKey]
	if other, taken := s.names[body.Name]; taken && other != holder {
		return "", "NameInUse"
	}

	if !known || s.removed[holder] {
		holder = fmt.Sprintf("worker%d", len(s.keys)+1)
		s.workers[body.LastingKey], s.keys[holder] = holder, lasting
	}

	s.names[body.Name], s.used[token] = holder, body.LastingKey

	return holder, ""
}

// workerOfCertificate is the server's check at each request.
func (s *stand) workerOfCertificate(request *http.Request) (string, int, string) {
	holder, err := spiffe.WorkerAtRequest(request.TLS, s.domain, s.now())
	if err != nil {
		return "", http.StatusUnauthorized, "InvalidCertificate"
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.removed[holder.Part()] {
		return "", http.StatusForbidden, "WorkerRemoved"
	}

	return holder.Part(), 0, ""
}

func (s *stand) workerOfStatement(request *http.Request, csr string) (string, int, string) {
	holder, err := spiffe.CheckRenewalStatement(
		spiffe.NewSecret(request.Header.Get("Authorization")), s.domain,
		func(holder spiffe.ID) (crypto.PublicKey, error) {
			s.mu.Lock()
			defer s.mu.Unlock()

			return s.keys[holder.Part()], nil
		}, spiffe.NewSecret(csr), s.now(),
	)
	if err != nil {
		return "", http.StatusUnauthorized, "InvalidStatement"
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.removed[holder.Part()] {
		return "", http.StatusForbidden, "WorkerRemoved"
	}

	return holder.Part(), 0, ""
}

func (s *stand) renew(writer http.ResponseWriter, request *http.Request) {
	var body worker.RenewalRequest

	err := json.UnmarshalRead(request.Body, &body)
	if err != nil {
		refuse(writer, request, http.StatusBadRequest, "InvalidRequest")

		return
	}

	var (
		holder, code string
		status       int
	)

	switch {
	case len(request.TLS.PeerCertificates) == 0:
		holder, status, code = s.workerOfStatement(request, body.CertificateRequest)
	case request.Header.Get("Authorization") != "":
		status, code = http.StatusUnauthorized, "TooManyProofs"
	default:
		holder, status, code = s.workerOfCertificate(request)
	}

	if code != "" {
		refuse(writer, request, status, code)

		return
	}

	certificate, err := s.certify(holder, body.CertificateRequest)
	if err != nil {
		refuse(writer, request, http.StatusBadRequest, "InvalidRequest")

		return
	}

	s.mu.Lock()
	s.secrets = append(s.secrets, body.CertificateRequest)
	sequence := s.sequence
	s.mu.Unlock()

	s.answer(writer, request, http.StatusOK, worker.RenewalAnswer{
		Certificate: certificate, TrustBundle: s.ca.bundle(s.t, sequence),
	})
}

// proven answers every route that needs a worker's certificate.
func (s *stand) proven(writer http.ResponseWriter, request *http.Request) {
	holder, status, code := s.workerOfCertificate(request)
	if code != "" {
		refuse(writer, request, status, code)

		return
	}

	var who worker.Worker

	who.Id = holder

	s.answer(writer, request, http.StatusOK, who)
}
