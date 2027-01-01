// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A running server with its worker API and workload API on loopback, and a worker of
// the tests' own.

package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	modelsserver "go.tbhb.dev/afakt/internal/modules/models/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	secretsserver "go.tbhb.dev/afakt/internal/modules/secrets/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadsserver "go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/testutil"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

const (
	pastedOrigin = "https://worker-api.example.test:9440"
	// The address that the server says supervisors use.
	supervisorOrigin = "https://workload-api.example.test:9441"
	testVersion      = "test"
	joinPath         = "/v1/join"
	renewPath        = "/v1/token"
	whoamiPath       = "/v1/whoami"
	grantsPath       = "/api/v1/worker-tokens"
	workersPath      = "/api/v1/workers"
	csrBlockType     = "CERTIFICATE REQUEST"
	startLimit       = 60 * time.Second
	// quickCycle caps ordinary test reports. The worker can report sooner when
	// there is news, but need not wait ten seconds after an immediate answer.
	quickCycle = time.Second
	// watchedHold gives a test time to act on a report that is already waiting.
	watchedHold = 4 * time.Second
)

// testClock is the computer's clock, moved by as much as a test says.
type testClock struct {
	mutex  sync.Mutex
	offset time.Duration
}

func (c *testClock) Now() time.Time {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	return time.Now().Add(c.offset)
}

func (c *testClock) set(offset time.Duration) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.offset = offset
}

// serverLog is everything that a server writes to its log.
type serverLog struct {
	mutex sync.Mutex
	text  bytes.Buffer
}

func (l *serverLog) Write(p []byte) (int, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	count, _ := l.text.Write(p) // A buffer never fails.

	return count, nil
}

func (l *serverLog) String() string {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	return l.text.String()
}

// authorityIssuer is what a test asks of the server's authority, to make proofs that
// no route of the server gives out yet.
type authorityIssuer interface {
	issuer
	WorkloadToken(
		ctx context.Context, wanted identity.WorkloadToken,
	) (identity.Token, error)
	WorkloadCertificate(
		ctx context.Context, workloadID string, request secrets.Bytes,
	) (*x509.Certificate, error)
	ForgetWorkerCertificates(ctx context.Context, workerID string) error
}

// testServer is one run of the server, with what a test reaches behind it.
type testServer struct {
	t     *testing.T
	dir   string
	key   string // The file of the secret store's key.
	clock *testClock
	// vouched is the clock of the 24 hours of a supervisor's renewals.
	vouched *testClock
	log     *serverLog
	args    []string // Beside the data folder and the health address.
	// cycle is how often the worker program reports.
	cycle      time.Duration
	reportWait func(workloads.Report) time.Duration
	// models changes what the gateway for model requests gets, or is nil.
	models func(*modelsserver.Deps)

	// Set by the server's wiring before it listens.
	keys   secrets.ServerKeys
	db     *database.DB
	issuer authorityIssuer

	workerAPI, workloadAPI *remoteAPI

	address   string     // Of the worker API, as https://host:port.
	front     *portRelay // The port in front of the worker API, or nil.
	workloads string     // Of the workload API, in the same form.
	// remote are the muxes of the worker API and the workload API.
	remote []*http.ServeMux
	cancel context.CancelFunc
	done   chan int
	code   int
	ended  bool

	// Extra routes that a test adds to the wiring, or nil.
	fixtures func(*secretsserver.Module, moduleDeps)
	// Stand-in dependencies for the workloads module, or nil.
	standIn func(*workloadsserver.Deps)

	// Also set by the wiring: the server's own certificate.
	certificate spiffe.CertificateSource

	traffic traffic

	// Every answer of the server, apart from those that carry a pasted string.
	answers  []string
	answered sync.Mutex // Requests run beside each other.
	secrets  []string   // What no log, record or answer may have.
}

// newTestServer makes the folder and the key file of a server, without starting it.
func newTestServer(t *testing.T) *testServer {
	t.Helper()

	folder, err := testutil.ShortFolder("wa")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	key := filepath.Join(t.TempDir(), "key")
	writeKey(t, key, "k")

	server := new(testServer)
	// The server has to make its folder itself: on Windows, it takes only one that afakt
	// has made.
	server.t, server.dir, server.key = t, filepath.Join(folder, "d"), key
	server.clock, server.vouched, server.log = new(testClock), new(testClock), new(serverLog)
	server.cycle = quickCycle
	server.reportWait = func(workloads.Report) time.Duration { return quickCycle }

	return server
}

// workerAPIArgs are the flags of a server with a worker API and a workload API, each
// on a free port.
func (s *testServer) workerAPIArgs() []string {
	return []string{
		"--secrets-key-file=" + s.key,
		"--worker-api-origin=" + pastedOrigin,
		"--worker-api-address=127.0.0.1",
		"--worker-api-port=0",
		"--workload-api-origin=" + supervisorOrigin,
		"--workload-api-address=127.0.0.1",
		"--workload-api-port=0",
	}
}

// startWorkerAPI starts a server with a worker API.
func startWorkerAPI(t *testing.T) *testServer {
	t.Helper()

	server := newTestServer(t)
	server.start(server.workerAPIArgs()...)

	return server
}

// watchReports announces when a report that echoes a known control number can be woken.
func (s *testServer) watchReports() <-chan time.Time {
	waiting := make(chan time.Time, 1)
	s.reportWait = func(report workloads.Report) time.Duration {
		if report.Control == nil {
			return quickCycle
		}

		select {
		case waiting <- time.Now():
		default:
		}

		return watchedHold
	}

	return waiting
}

// moduleStandIn gives the module of workloads what the test has in place of its own.
func (s *testServer) moduleStandIn(module *workloadsserver.Deps) {
	module.ReportWait = s.reportWait
	if s.standIn != nil {
		s.standIn(module)
	}
}

// modules is the server's own wiring, with the test's clock, and keeps what the test
// reaches.
func (s *testServer) modules() moduleSet {
	mods := defaultModules()
	mods.register = func(deps moduleDeps) (moduleHooks, error) {
		deps.now, deps.vouchClock = s.clock.Now, s.vouched.Now
		deps.standIn = s.moduleStandIn
		deps.models = s.models

		module, hooks, err := wireModules(deps)
		if err != nil {
			return moduleHooks{}, err
		}

		s.keys, s.db = module.ForIdentity(), deps.db

		if s.fixtures != nil {
			s.fixtures(module, deps)
		}

		if hooks.workerAPI != nil {
			found, ok := hooks.workerAPI.trust.issuer.(authorityIssuer)
			if !ok {
				s.t.Error("the authority has other methods")
			}

			s.issuer, s.certificate = found, hooks.workerAPI.trust.certificate
			s.remote = []*http.ServeMux{hooks.workerAPI.mux, hooks.workloadAPI.mux}
			hooks.workerAPI.caller = s.traffic.noting(hooks.workerAPI.caller)
			s.workerAPI, s.workloadAPI = hooks.workerAPI, hooks.workloadAPI
		}

		return hooks, nil
	}

	return mods
}

// launch runs the server with these flags, without waiting for it.
func (s *testServer) launch(args ...string) {
	s.args = args
	s.log = new(serverLog)

	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.done, s.ended = cancel, make(chan int, 1), false

	all := append([]string{
		"--data-dir=" + s.dir, testHealthFlag, "--log-level=debug",
	}, args...)

	proc := newTestProcess(all, io.Discard, s.log, testVersion)
	mods := s.modules()

	go func() { s.done <- run(ctx, proc, mods) }()

	s.t.Cleanup(s.stop)
}

// start runs the server, and waits until its listeners serve.
func (s *testServer) start(args ...string) {
	s.t.Helper()
	s.launch(args...)

	listeners := []string{"api", "link", "health"}
	if s.hasOrigin() {
		listeners = append(listeners, workerAPIListener, workloadAPIListener)
	}

	for _, listener := range listeners {
		address := s.await(listener)

		switch listener {
		case workerAPIListener:
			if s.front != nil {
				s.front.lead(address)
				address = s.front.address
			}

			s.address = "https://" + address
		case workloadAPIListener:
			s.workloads = "https://" + address
		}
	}
}

func (s *testServer) hasOrigin() bool {
	for _, arg := range s.args {
		if strings.HasPrefix(arg, "--worker-api-origin=") {
			return true
		}
	}

	return false
}

// await returns the address in the line of the log that says that a listener listens.
func (s *testServer) await(listener string) string {
	s.t.Helper()

	line := regexp.MustCompile(
		`"msg":"listening","listener":"` + listener + `","address":"([^"]+)"`,
	)

	for deadline := time.Now().Add(startLimit); time.Now().Before(deadline); {
		if found := line.FindStringSubmatch(s.log.String()); found != nil {
			return found[1]
		}

		select {
		case code := <-s.done:
			s.done <- code

			s.t.Fatalf("the server ended with %d: %s", code, s.log)
		case <-time.After(10 * time.Millisecond):
		}
	}

	s.t.Fatalf("no listener %q: %s", listener, s.log)

	return ""
}

// exit waits for a server that ends by itself, and returns its status.
func (s *testServer) exit() int {
	s.t.Helper()

	if s.ended {
		return s.code
	}

	select {
	case s.code = <-s.done:
		s.ended = true
	case <-time.After(startLimit):
		s.t.Fatalf("the server doesn't end: %s", s.log)
	}

	return s.code
}

func (s *testServer) stop() {
	if s.cancel == nil || s.ended {
		return
	}

	// No new connection goes to a port that the server is about to give up.
	if s.front != nil {
		s.front.lead("")
	}

	s.cancel()

	if code := s.exit(); code != 0 {
		s.t.Logf("the server ended with %d: %s", code, s.log)
	}
}

// answer is what a request got.
type answer struct {
	status int
	code   string
	body   []byte
	header http.Header
}

func (a answer) String() string { return strings.TrimSpace(http.StatusText(a.status) + " " + a.code) }

// is says whether an answer has this status and this problem code.
func (a answer) is(status int, code string) bool { return a.status == status && a.code == code }

func newAnswer(status int, header http.Header, body []byte) answer {
	var problem struct {
		Code string `json:"code"`
	}

	_ = json.Unmarshal(body, &problem) // An answer that succeeds has no code.

	var got answer

	got.status, got.code, got.body, got.header = status, problem.Code, body, header

	return got
}

// keepAnswer keeps an answer for the search for secrets.
func (s *testServer) keepAnswer(body []byte) {
	s.answered.Lock()
	defer s.answered.Unlock()

	s.answers = append(s.answers, string(body))
}

// admin sends a request of the operator, on the server's Unix socket.
func (s *testServer) admin(method, path string, header ...string) answer {
	s.t.Helper()

	return s.adminWith(method, path, nil, header...)
}

// adminWith is [testServer.admin] with a JSON body, unless content is nil.
func (s *testServer) adminWith(
	method, path string, content []byte, header ...string,
) answer {
	var none answer

	s.t.Helper()

	client := unixClient(filepath.Join(s.dir, apiSocketFile))

	request, err := http.NewRequestWithContext(
		s.t.Context(), method, "http://unix"+path, bytes.NewReader(content),
	)
	if err != nil || request == nil {
		s.t.Fatal(err)

		return none
	}

	if content != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	setHeaders(request, header)
	got := s.do(client, request)

	if method != http.MethodPost || path != grantsPath {
		s.keepAnswer(got.body)
	}

	return got
}

// setHeaders puts pairs of names and values on a request.
func setHeaders(request *http.Request, pairs []string) {
	for i := 0; i+1 < len(pairs); i += 2 {
		request.Header.Add(pairs[i], pairs[i+1])
	}
}

func (s *testServer) do(client *http.Client, request *http.Request) answer {
	var none answer

	s.t.Helper()

	response, err := client.Do(request)
	if err != nil || response == nil {
		s.t.Fatal(err)

		return none
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		s.t.Fatal(err)
	}

	return newAnswer(response.StatusCode, response.Header, body)
}

// pasted is the string that a person pastes on the worker's computer, read.
type pasted struct {
	Address     string          `json:"address"`
	TrustDomain string          `json:"trustDomain"`
	TrustBundle json.RawMessage `json:"trustBundle"`
	JoinToken   string          `json:"joinToken"`

	id     string // Of the worker token.
	domain spiffe.TrustDomain
	bundle spiffe.Bundle
}

// newToken creates a worker token, and reads its pasted string.
func (s *testServer) newToken() pasted {
	s.t.Helper()

	got := s.admin(http.MethodPost, grantsPath)

	var created struct {
		ID    string `json:"id"`
		Token string `json:"token"`
	}

	err := json.Unmarshal(got.body, &created)
	text, found := strings.CutPrefix(created.Token, "afakt_wt_")

	if err != nil || got.status != http.StatusCreated || !found {
		s.t.Fatalf("create a worker token: %s %s", got, got.body)
	}

	data, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		s.t.Fatal(err)
	}

	var read pasted

	read.id = created.ID

	err = json.Unmarshal(data, &read)
	if err != nil {
		s.t.Fatal(err)
	}

	read.domain, err = spiffe.ParseTrustDomain(read.TrustDomain)
	if err != nil {
		s.t.Fatal(err)
	}

	read.bundle, err = spiffe.ParseBundle(read.domain, read.TrustBundle)
	if err != nil {
		s.t.Fatal(err)
	}

	s.secrets = append(s.secrets, created.Token, text, read.JoinToken)

	return read
}

// joiner is a worker of the tests' own.
type joiner struct {
	server  *testServer
	token   pasted
	name    string
	key     *ecdsa.PrivateKey // Of the certificate.
	lasting *ecdsa.PrivateKey
	public  string // The lasting key's public half in PEM.
	csr     string

	id          string // After the join.
	certificate *tls.Certificate
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil || key == nil {
		panic(fmt.Sprint("make a key: ", err))
	}

	t.Helper()

	return key
}

// request makes a certificate request for a key. With names, it asks for them and for
// the rights of an authority.
func (s *testServer) request(key *ecdsa.PrivateKey, names ...*url.URL) string {
	s.t.Helper()

	template := new(x509.CertificateRequest)
	template.URIs = names

	if len(names) > 0 {
		// The extension basicConstraints with CA true.
		template.ExtraExtensions = []pkix.Extension{{
			Id: asn1.ObjectIdentifier{2, 5, 29, 19}, Critical: true,
			Value: []byte{0x30, 0x03, 0x01, 0x01, 0xff},
		}}
	}

	der, err := x509.CreateCertificateRequest(rand.Reader, template, key)
	if err != nil {
		s.t.Fatal(err)
	}

	block := &pem.Block{Type: csrBlockType, Headers: nil, Bytes: der}
	text := string(pem.EncodeToMemory(block))
	s.secrets = append(s.secrets, strings.Split(text, "\n")[1])

	return text
}

func (s *testServer) newJoiner(token pasted, name string) *joiner {
	s.t.Helper()

	worker := new(joiner)
	worker.server, worker.token, worker.name = s, token, name
	worker.key, worker.lasting = newKey(s.t), newKey(s.t)
	worker.csr = s.request(worker.key)

	der, err := x509.MarshalPKIXPublicKey(&worker.lasting.PublicKey)
	if err != nil {
		s.t.Fatal(err)
	}

	block := &pem.Block{Type: "PUBLIC KEY", Headers: nil, Bytes: der}
	worker.public = string(pem.EncodeToMemory(block))

	return worker
}

// tokenSubject is the subject of the join token.
func (w *joiner) tokenSubject() spiffe.ID {
	w.server.t.Helper()

	subject, err := spiffe.ReadJoinToken(spiffe.NewSecret(w.token.JoinToken), w.token.domain)
	if err != nil {
		w.server.t.Fatal(err)
	}

	return subject
}

// workerSubject is the ID of the worker that has joined.
func (w *joiner) workerSubject() spiffe.ID {
	w.server.t.Helper()

	subject, err := spiffe.WorkerID(w.token.domain, w.id)
	if err != nil {
		w.server.t.Fatal(err)
	}

	return subject
}

// statement signs a statement for a certificate request, as a worker does.
func (w *joiner) statement(subject spiffe.ID, csr string, now time.Time) string {
	w.server.t.Helper()

	signed, err := spiffe.SignStatement(
		spiffe.NewKey(w.lasting), subject, spiffe.NewSecret(csr), now,
	)
	if err != nil {
		w.server.t.Fatal(err)
	}

	w.server.secrets = append(w.server.secrets, signed.Reveal())

	return signed.Reveal()
}

func (w *joiner) joinStatement() string {
	return w.statement(w.tokenSubject(), w.csr, time.Now())
}

// joinBody is the body of the worker's join, with this statement.
func (w *joiner) joinBody(statement string) worker.JoinRequest {
	return worker.JoinRequest{
		Name: w.name, LastingKey: w.public, CertificateRequest: w.csr, Statement: statement,
		Version: testVersion,
		Labels: worker.WorkerReportLabels{
			Os: "windows", Architecture: "arm64", Hypervisor: "hcs",
		},
	}
}

// client keeps one connection to the worker API, and accepts only the server's own
// certificate. It shows certificate, if it isn't nil.
func (s *testServer) client(bundle spiffe.Bundle, certificate *tls.Certificate) *http.Client {
	s.t.Helper()

	var source spiffe.CertificateSource
	if certificate != nil {
		source = func() (*tls.Certificate, error) { return certificate, nil }
	}

	transport := new(http.Transport)
	transport.TLSClientConfig = spiffe.ClientConfig(func() spiffe.Bundle { return bundle }, source)
	transport.ForceAttemptHTTP2 = true
	s.t.Cleanup(transport.CloseIdleConnections)

	client := new(http.Client)
	client.Transport, client.Timeout = transport, 30*time.Second

	return client
}

// send sends a request to the worker API, with a JSON body unless body is nil.
func (s *testServer) send(
	client *http.Client, method, path string, body any, authorization ...string,
) (answer, error) {
	s.t.Helper()

	return s.sendTo(client, method, s.address+path, body, authorization...)
}

func (s *testServer) sendTo(
	client *http.Client, method, target string, body any, authorization ...string,
) (answer, error) {
	s.t.Helper()

	var (
		content []byte
		none    answer
	)

	if body != nil {
		var err error

		content, err = json.Marshal(body)
		if err != nil {
			s.t.Fatal(err)
		}
	}

	request, err := http.NewRequestWithContext(
		s.t.Context(), method, target, bytes.NewReader(content),
	)
	if err != nil || request == nil {
		s.t.Fatal(err)

		return none, fmt.Errorf("ask the worker API: %w", err)
	}

	request.Header.Set("Content-Type", "application/json")

	for _, value := range authorization {
		request.Header.Add("Authorization", value)
	}

	response, err := client.Do(request)
	if err != nil || response == nil {
		return none, fmt.Errorf("ask the worker API: %w", err)
	}

	defer func() { _ = response.Body.Close() }()

	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return none, fmt.Errorf("read the answer: %w", err)
	}

	got := newAnswer(response.StatusCode, response.Header, raw)
	s.keepAnswer(raw)

	return got, nil
}

// must sends a request that has to get an answer.
func (s *testServer) must(
	client *http.Client, method, path string, body any, authorization ...string,
) answer {
	s.t.Helper()

	got, err := s.send(client, method, path, body, authorization...)
	if err != nil {
		s.t.Fatal(err)
	}

	return got
}

// certificateOf reads the certificate in an answer, for the worker's key.
func (w *joiner) certificateOf(body []byte) *tls.Certificate {
	w.server.t.Helper()

	var signed worker.RenewalAnswer

	err := json.Unmarshal(body, &signed)
	block, _ := pem.Decode([]byte(signed.Certificate))

	if err != nil || block == nil {
		w.server.t.Fatalf("no certificate in %s: %v", body, err)
	}

	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		w.server.t.Fatal(err)
	}

	return presented(block.Bytes, w.key, leaf)
}

// presented is a certificate with its key, as a client shows it.
func presented(der []byte, key *ecdsa.PrivateKey, leaf *x509.Certificate) *tls.Certificate {
	shown := new(tls.Certificate)
	shown.Certificate, shown.PrivateKey, shown.Leaf = [][]byte{der}, key, leaf

	return shown
}

// sendJoin sends the worker's join as it should be.
func (w *joiner) sendJoin(client *http.Client) (answer, error) {
	return w.server.send(client, http.MethodPost, joinPath, w.joinBody(w.joinStatement()),
		"Bearer "+w.token.JoinToken)
}

// join joins, and keeps the ID and the certificate.
func (w *joiner) join() {
	w.server.t.Helper()

	got, err := w.sendJoin(w.server.client(w.token.bundle, nil))
	if err != nil || got.status != http.StatusCreated {
		w.server.t.Fatalf("join: %v %s %s", err, got, got.body)
	}

	var joined struct {
		Worker struct {
			ID string `json:"id"`
		} `json:"worker"`
	}

	err = json.Unmarshal(got.body, &joined)
	if err != nil {
		w.server.t.Fatal(err)
	}

	w.id, w.certificate = joined.Worker.ID, w.certificateOf(got.body)
}

// joined starts a worker token and a worker that has joined with it.
func (s *testServer) joined(name string) *joiner {
	s.t.Helper()

	worker := s.newJoiner(s.newToken(), name)
	worker.join()

	return worker
}

// held is a client with the worker's certificate, which keeps its connection.
func (w *joiner) held() *http.Client {
	return w.server.client(w.token.bundle, w.certificate)
}

// renewal is the body of a renewal for a new certificate request.
func (w *joiner) renewal() (worker.RenewalRequest, string) {
	csr := w.server.request(w.key)

	return worker.RenewalRequest{CertificateRequest: csr}, csr
}

// record is a row of the audit log.
type record struct {
	action, actor, worker, token, name, address, key, serial, rule string
	count                                                          int
}

// querier runs statements on a module's tables.
func (s *testServer) querier(module string) *database.Statements {
	s.t.Helper()

	querier, err := s.db.For(module).Querier(s.t.Context())
	if err != nil || querier == nil {
		s.t.Fatal(err)

		return new(database.Statements) // For the nil analyzer.
	}

	return querier
}

// records reads the audit log, the oldest first.
func (s *testServer) records() []record {
	s.t.Helper()

	rows, err := s.querier("audit").QueryContext(s.t.Context(), `SELECT action, actor, worker_id,
		worker_token_id, name, address, key_sha256, serial, rule, count
		FROM audit_events ORDER BY sequence`)
	if err != nil || rows == nil {
		s.t.Fatal(err)

		return nil
	}

	defer func() { _ = rows.Close() }()

	var found []record

	for rows.Next() {
		var (
			one    record
			fields [8]sql.NullString
			count  sql.NullInt64
		)

		err = rows.Scan(&one.action, &fields[0], &fields[1], &fields[2], &fields[3],
			&fields[4], &fields[5], &fields[6], &fields[7], &count)
		if err != nil {
			s.t.Fatal(err)
		}

		one.actor, one.worker, one.token = fields[0].String, fields[1].String, fields[2].String
		one.name, one.address, one.key = fields[3].String, fields[4].String, fields[5].String
		one.serial, one.rule, one.count = fields[6].String, fields[7].String, int(count.Int64)
		found = append(found, one)
	}

	err = rows.Err()
	if err != nil {
		s.t.Fatal(err)
	}

	return found
}

// recordsOf returns the records of one action.
func (s *testServer) recordsOf(action string) []record {
	s.t.Helper()

	var found []record

	for _, one := range s.records() {
		if one.action == action {
			found = append(found, one)
		}
	}

	return found
}

// count reads one number from a module's tables.
func (s *testServer) count(module, query string) int {
	s.t.Helper()

	var found int

	err := s.querier(module).QueryRowContext(s.t.Context(), query).Scan(&found)
	if err != nil {
		s.t.Fatal(err)
	}

	return found
}

func (s *testServer) execute(module, statement string) {
	s.t.Helper()

	_, err := s.querier(module).ExecContext(s.t.Context(), statement)
	if err != nil {
		s.t.Fatal(err)
	}
}

func secretBytes(text string) secrets.Bytes { return secrets.NewBytes([]byte(text)) }

func writeKey(t *testing.T, path, fill string) {
	t.Helper()

	encoded := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte(fill), 32))

	err := os.WriteFile(path, []byte(encoded+"\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

// concurrent sends one join of many, and returns its status and code. It reports a
// failure to the test's goroutine as its answer.
func (s *testServer) concurrent(client *http.Client, body any, authorization string) string {
	content, err := json.Marshal(body)
	if err != nil {
		return err.Error()
	}

	request, err := http.NewRequestWithContext(
		s.t.Context(), http.MethodPost, s.address+joinPath, bytes.NewReader(content),
	)
	if err != nil || request == nil {
		return fmt.Sprint(err)
	}

	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", authorization)

	response, err := client.Do(request)
	if err != nil || response == nil {
		return fmt.Sprint(err)
	}

	defer func() { _ = response.Body.Close() }()

	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return err.Error()
	}

	return cell(newAnswer(response.StatusCode, response.Header, raw))
}

// traffic is what has reached the worker API of a server, over all its runs.
type traffic struct {
	mutex  sync.Mutex
	routes []string
	proofs []string // Each token, statement and certificate request.
}

// noting keeps the route and the proofs of each request, and leaves the body as it
// was.
func (tr *traffic) noting(
	caller func(*http.Request) (httpserver.Caller, error),
) func(*http.Request) (httpserver.Caller, error) {
	return func(request *http.Request) (httpserver.Caller, error) {
		var sent struct {
			Statement          string `json:"statement"`
			CertificateRequest string `json:"certificateRequest"`
		}

		if request.Pattern == "POST "+joinPath || request.Pattern == "POST "+renewPath {
			raw, err := io.ReadAll(io.LimitReader(request.Body, 1<<20))
			if err == nil {
				request.Body = io.NopCloser(bytes.NewReader(raw))
				_ = json.Unmarshal(raw, &sent) // Another body has no proof.
			}
		}

		proofs := []string{sent.Statement}
		if token, ok := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer "); ok {
			proofs = append(proofs, token)
		}

		if lines := strings.Split(sent.CertificateRequest, "\n"); len(lines) > 1 {
			proofs = append(proofs, lines[1])
		}

		tr.mutex.Lock()
		tr.routes = append(tr.routes, request.Pattern)

		for _, proof := range proofs {
			if proof != "" {
				tr.proofs = append(tr.proofs, proof)
			}
		}

		tr.mutex.Unlock()

		return caller(request)
	}
}

// requests are the routes of each request of the worker API so far.
func (s *testServer) requests() []string {
	s.traffic.mutex.Lock()
	defer s.traffic.mutex.Unlock()

	return slices.Clone(s.traffic.routes)
}

// renewalsAsked counts the requests for a new certificate.
func (s *testServer) renewalsAsked() int {
	count := 0

	for _, one := range s.requests() {
		if one == "POST "+renewPath {
			count++
		}
	}

	return count
}

// proofs are what callers of the worker API have shown.
func (s *testServer) proofs() []string {
	s.traffic.mutex.Lock()
	defer s.traffic.mutex.Unlock()

	return slices.Clone(s.traffic.proofs)
}

// wire is the worker API's client with the worker's certificate. Unlike held, it
// makes an error of an answer that refuses.
func (w *joiner) wire() *worker.ClientWithResponses {
	w.server.t.Helper()

	transport, err := sdk.New(sdk.Config{
		Address: w.server.address, Socket: "", CheckPeer: nil, Timeout: 30 * time.Second,
		MaxAnswer: 0,
		TLS: spiffe.ClientConfig(
			func() spiffe.Bundle { return w.token.bundle },
			func() (*tls.Certificate, error) { return w.certificate, nil },
		),
	})
	if err != nil || transport == nil {
		w.server.t.Fatal(err)

		return new(worker.ClientWithResponses) // For the nil analyzer.
	}

	w.server.t.Cleanup(transport.CloseIdleConnections)

	client, err := worker.NewClientWithResponses(transport.URL(), worker.WithHTTPClient(transport))
	if err != nil || client == nil {
		w.server.t.Fatal(err)

		return new(worker.ClientWithResponses)
	}

	return client
}
