// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe_test

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptrace"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// workerHeader is where a test's handler puts the worker that it saw.
const workerHeader = "Worker"

// server is an HTTPS server on loopback, with what it refused and logged.
type server struct {
	url string

	mutex    sync.Mutex
	refusals []error
	log      strings.Builder
}

func (s *server) Write(line []byte) (int, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	n, _ := s.log.Write(line) // A strings.Builder never fails.

	return n, nil
}

func (s *server) refuse(err error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	s.refusals = append(s.refusals, err)
}

func (s *server) refused() []error {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	return s.refusals
}

func (s *server) logged() string {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	return s.log.String()
}

func onlyHTTP2() *http.Protocols {
	protocols := new(http.Protocols)
	protocols.SetHTTP2(true)

	return protocols
}

func listen(tb testing.TB) net.Listener {
	tb.Helper()

	var config net.ListenConfig

	listener, err := config.Listen(tb.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		tb.Fatal(err)
	}

	return listener
}

func serve(tb testing.TB, config *tls.Config, handler http.HandlerFunc) *server {
	tb.Helper()

	served := new(server)
	verify := config.VerifyConnection
	config.VerifyConnection = func(state tls.ConnectionState) error {
		err := verify(state)
		if err != nil {
			served.refuse(err)
		}

		return err
	}

	listener := listen(tb)
	served.url = "https://" + listener.Addr().String()
	running := new(http.Server)
	running.Handler, running.TLSConfig, running.Protocols = handler, config, onlyHTTP2()
	running.ErrorLog = slog.NewLogLogger(slog.NewTextHandler(served, nil), slog.LevelError)
	running.ReadHeaderTimeout = time.Minute

	done := make(chan error, 1)

	go func() { done <- running.ServeTLS(listener, "", "") }()

	tb.Cleanup(func() {
		_ = running.Close()

		err := <-done
		if !errors.Is(err, http.ErrServerClosed) {
			tb.Error(err)
		}
	})

	return served
}

// workerAPI serves the worker API with the deployment's own certificate.
func workerAPI(tb testing.TB, dep deployment, handler http.HandlerFunc) *server {
	tb.Helper()

	return serve(tb,
		spiffe.WorkerAPIConfig(dep.Trust(tb), spiffetest.Source(dep.Server(tb))), handler)
}

func client(tb testing.TB, config *tls.Config) *http.Client {
	tb.Helper()

	transport := new(http.Transport)
	transport.TLSClientConfig, transport.Protocols = config, onlyHTTP2()
	tb.Cleanup(transport.CloseIdleConnections)

	caller := new(http.Client)
	caller.Transport = transport

	return caller
}

// answer is what a server said.
type answer struct {
	status int
	worker string
	body   string
	state  *tls.ConnectionState
}

func get(tb testing.TB, caller *http.Client, url string) (answer, error) {
	tb.Helper()

	request, err := http.NewRequestWithContext(tb.Context(), http.MethodGet, url, nil)
	must(tb, err)

	response, err := caller.Do(request)
	if err != nil {
		return answer{status: 0, worker: "", body: "", state: nil}, fmt.Errorf("get: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	must(tb, err)

	return answer{
		status: response.StatusCode, worker: response.Header.Get(workerHeader),
		body: string(body), state: response.TLS,
	}, nil
}

// workerHandler answers with the worker of each request, by the test's clock.
func workerHandler(dep deployment, now func() time.Time) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		worker, err := spiffe.WorkerAtRequest(request.TLS, dep.Domain, now())
		if err != nil {
			http.Error(writer, err.Error(), http.StatusForbidden)

			return
		}

		writer.Header().Set(workerHeader, worker.String())
	}
}

// wrongCertificates are what nobody may show as the server, or as a worker.
func wrongCertificates(tb testing.TB, dep deployment) map[string]*tls.Certificate {
	tb.Helper()

	other := spiffetest.NewAuthority(tb, prodDomain)
	foreign := spiffetest.NewAuthority(tb, otherDomain)
	server := spiffe.ServerID(dep.Domain).String()
	worker := dep.worker.String()
	issue := func(uris ...string) *tls.Certificate { return dep.Issue(tb, uris) }

	return map[string]*tls.Certificate{
		"the server of another authority":  other.Server(tb),
		"a worker of another authority":    other.Worker(tb, workerA),
		"the server of another deployment": foreign.Server(tb),
		"server with two URIs":             issue(server, worker),
		"worker with two URIs":             issue(worker, server),
		"server that may sign":             dep.Issue(tb, []string{server}, spiffetest.MaySign),
		"worker that may sign":             dep.Issue(tb, []string{worker}, spiffetest.MaySign),
		"a longer path below server":       issue(server + "/a"),
		"a longer path below worker":       issue(worker + "/a"),
		nameNoURI:                          issue(),
		"an ordinary certificate":          issue("https://example.com"),
		nameWorkload:                       dep.Workload(tb, workloadA),
		"an ended one": dep.Issue(tb, []string{worker},
			spiffetest.Ends(time.Now().Add(-time.Minute))),
	}
}

// The certificates in the table "Each pair" of the threat model, at the worker API,
// over TLS: a worker's works, and a join has none.
func TestWorkerAPITakesAWorkerOrNobody(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	checkTakesCallerOrNobody(t, dep, workerAPI(t, dep, workerHandler(dep, time.Now)),
		dep.Worker(t, workerA), dep.worker.String())
}

func checkTakesCallerOrNobody(
	t *testing.T, dep deployment, served *server, good *tls.Certificate, wantID string,
) {
	t.Helper()

	got, err := get(t, client(t, spiffe.ClientConfig(dep.Trust(t), spiffetest.Source(good))),
		served.url)
	if err != nil || got.status != http.StatusOK || got.worker != wantID {
		t.Errorf("caller got %+v, %v", got, err)
	}

	got, err = get(t, client(t, spiffe.ClientConfig(dep.Trust(t), nil)), served.url)
	if err != nil || got.status != http.StatusForbidden ||
		!strings.Contains(got.body, string(spiffe.CheckNoCertificate)) {
		t.Errorf("no certificate got %+v, %v", got, err)
	}
}

// refusedWith fails unless the server's first refusal is by one of the checks in want.
func refusedWith(tb testing.TB, served *server, want ...spiffe.Check) {
	tb.Helper()

	refusals := served.refused()
	if len(refusals) == 0 {
		tb.Fatal("the server refused nothing")
	}

	var refusal *spiffe.RefusalError
	if !errors.As(refusals[0], &refusal) || !slices.Contains(want, refusal.Check) {
		tb.Errorf("refused with %v", refusals[0])
	}
}

func TestWorkerAPIRefusesCertificates(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	wrong := wrongCertificates(t, dep)
	wrong[nameServer] = dep.Server(t)
	wrong[nameAF] = dep.AF(t, afA)
	wrong["af with worker's ID"] = dep.AF(t, workerA)

	for name, certificate := range wrong {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			served := workerAPI(t, dep,
				func(http.ResponseWriter, *http.Request) { t.Error("the request got through") })
			config := spiffe.ClientConfig(dep.Trust(t), spiffetest.Source(certificate))

			_, err := get(t, client(t, config), served.url)
			if err == nil {
				t.Fatal("the server answered")
			}

			refusedWith(t, served, spiffe.CheckSubject, spiffe.CheckCertificate)
		})
	}
}

// The workload API never requests a certificate, so none counts there.
func TestWorkloadAPIIgnoresCertificates(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)

	for name, certificate := range map[string]*tls.Certificate{
		nameWorker:   dep.Worker(t, workerA),
		nameWorkload: dep.Workload(t, workloadA),
		nameAF:       dep.AF(t, afA),
		nameServer:   dep.Server(t),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			served := serve(t, spiffe.WorkloadAPIConfig(spiffetest.Source(dep.Server(t))),
				func(writer http.ResponseWriter, request *http.Request) {
					if len(request.TLS.PeerCertificates) != 0 {
						writer.WriteHeader(http.StatusForbidden)
					}
				})
			config := spiffe.ClientConfig(dep.Trust(t), spiffetest.Source(certificate))

			got, err := get(t, client(t, config), served.url)
			if err != nil || got.status != http.StatusOK {
				t.Errorf("got %+v, %v", got, err)
			}
		})
	}
}

// count runs a server with this certificate, and counts the bytes that a client sends
// through the encryption, up to the first one.
func count(tb testing.TB, certificate *tls.Certificate) (string, <-chan int) {
	tb.Helper()

	listener := listen(tb)
	received := make(chan int, 1)
	config := new(tls.Config)
	config.MinVersion, config.NextProtos = tls.VersionTLS13, []string{"h2"}
	config.Certificates = []tls.Certificate{*certificate}

	go func() {
		accepted, err := listener.Accept()
		if err != nil {
			received <- -1

			return
		}

		connection := tls.Server(accepted, config)
		defer func() { _ = connection.Close() }()

		// The first read runs the handshake. One byte shows a request's start.
		n, _ := connection.Read(make([]byte, 1))
		received <- n
	}()

	tb.Cleanup(func() { _ = listener.Close() })

	return "https://" + listener.Addr().String(), received
}

// send posts a join's token to a server that counts what it gets.
func send(tb testing.TB, dep deployment, certificate *tls.Certificate) (int, error) {
	tb.Helper()

	url, received := count(tb, certificate)
	worker := spiffetest.Source(dep.Worker(tb, workerA))
	caller := client(tb, spiffe.ClientConfig(dep.Trust(tb), worker))

	request, err := http.NewRequestWithContext(
		tb.Context(), http.MethodPost, url, strings.NewReader("join"),
	)
	if err != nil {
		tb.Fatal(err)
	}

	request.Header.Set("Authorization", spiffetest.Bearer(dep.JoinToken(tb, joinA)).Reveal())

	response, err := caller.Do(request)
	if err == nil {
		_ = response.Body.Close()

		tb.Fatal("the server answered")
	}

	return <-received, fmt.Errorf("send: %w", err)
}

// A client never sends a byte of its request to a server that isn't the server, even
// one with a certificate of the same trust domain.
func TestWrongServerGetsNothing(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	wrong := wrongCertificates(t, dep)
	wrong[nameWorker] = dep.Worker(t, workerA)
	wrong[nameAF] = dep.AF(t, afA)

	for name, certificate := range wrong {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := send(t, dep, certificate)

			var refusal *spiffe.RefusalError
			if got != 0 || !errors.As(err, &refusal) {
				t.Errorf("a wrong server got %d bytes: %v", got, err)
			}
		})
	}
}

// The right server does get the request, so the count above can fail.
func TestRightServerGetsTheRequest(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)

	got, err := send(t, dep, dep.Server(t))
	if got != 1 {
		t.Errorf("the right server got %d bytes: %v", got, err)
	}
}

// resumes sends two requests on two connections, with a client that's ready to resume,
// and says whether the second session resumed.
func resumes(
	tb testing.TB, dep deployment, config *tls.Config, cert *tls.Certificate,
) bool {
	tb.Helper()

	served := serve(tb, config, func(http.ResponseWriter, *http.Request) {})
	ready := spiffe.ClientConfig(dep.Trust(tb), spiffetest.Source(cert))
	ready.ClientSessionCache = tls.NewLRUClientSessionCache(1)
	ready.SessionTicketsDisabled = false
	caller := client(tb, ready)

	var resumed bool

	for range 2 {
		got, err := get(tb, caller, served.url)
		if err != nil || got.status != http.StatusOK {
			tb.Fatalf("got %+v, %v", got, err)
		}

		resumed = got.state.DidResume

		caller.CloseIdleConnections()
	}

	return resumed
}

// No session resumes, so each connection checks the certificates.
func TestNoSessionResumes(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	server := spiffetest.Source(dep.Server(t))
	worker := dep.Worker(t, workerA)

	for name, row := range map[string]struct {
		config *tls.Config
		cert   *tls.Certificate
	}{
		"worker API":    {spiffe.WorkerAPIConfig(dep.Trust(t), server), worker},
		"af API":        {spiffe.AFAPIConfig(dep.Trust(t), server), dep.AF(t, afA)},
		nameWorkloadAPI: {spiffe.WorkloadAPIConfig(server), worker},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if resumes(t, dep, row.config, row.cert) {
				t.Error("the session resumed")
			}
		})
	}

	// With tickets the same client does resume, so the test above can fail.
	t.Run("with tickets", func(t *testing.T) {
		t.Parallel()

		config := spiffe.WorkloadAPIConfig(server)
		config.SessionTicketsDisabled = false

		if !resumes(t, dep, config, worker) {
			t.Error("the session didn't resume")
		}
	})
}

// traced is get, with whether the request used an open connection.
func traced(tb testing.TB, caller *http.Client, url string) (answer, bool) {
	tb.Helper()

	var reused bool

	trace := new(httptrace.ClientTrace)
	trace.GotConn = func(info httptrace.GotConnInfo) { reused = info.Reused }

	request, err := http.NewRequestWithContext(
		httptrace.WithClientTrace(tb.Context(), trace), http.MethodGet, url, nil,
	)
	must(tb, err)

	response, err := caller.Do(request)
	if err != nil {
		tb.Fatal(err)
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	must(tb, err)

	return answer{
		status: response.StatusCode, worker: response.Header.Get(workerHeader),
		body: string(body), state: response.TLS,
	}, reused
}

// A request on an open connection fails once its certificate has ended.
func TestOpenConnectionEnds(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	checkOpenConnectionEnds(t, dep, dep.worker.String(), workerAPI, workerHandler)
}

func checkOpenConnectionEnds(
	t *testing.T,
	dep deployment,
	subject string,
	api func(testing.TB, deployment, http.HandlerFunc) *server,
	handler func(deployment, func() time.Time) http.HandlerFunc,
) {
	t.Helper()

	cert := dep.Issue(t, []string{subject}, spiffetest.Ends(time.Now().Add(time.Hour)))

	var ahead atomic.Int64

	clock := func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) }
	served := api(t, dep, handler(dep, clock))
	caller := client(t, spiffe.ClientConfig(dep.Trust(t), spiffetest.Source(cert)))

	got, reused := traced(t, caller, served.url)
	if got.status != http.StatusOK || reused {
		t.Fatalf("got %+v, reused %t", got, reused)
	}

	ahead.Store(int64(time.Hour + time.Minute))

	got, reused = traced(t, caller, served.url)
	if got.status != http.StatusForbidden || !reused ||
		!strings.Contains(got.body, string(spiffe.CheckExpiry)) {
		t.Errorf("got %+v, reused %t", got, reused)
	}
}

func connection(certificate *tls.Certificate) *tls.ConnectionState {
	state := new(tls.ConnectionState)
	state.PeerCertificates = append(state.PeerCertificates, certificate.Leaf)

	return state
}

func TestWorkerAtRequest(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	worker := dep.Worker(t, workerA)

	got, err := spiffe.WorkerAtRequest(connection(worker), dep.Domain, worker.Leaf.NotAfter)
	if err != nil || got != dep.worker {
		t.Errorf("got %s, %v", got, err)
	}

	foreign := spiffetest.NewAuthority(t, otherDomain).Worker(t, workerA)
	ended := worker.Leaf.NotAfter.Add(time.Second)

	var nobody spiffe.ID

	for name, row := range map[string]struct {
		state *tls.ConnectionState
		at    time.Time
		want  spiffe.Check
	}{
		"no connection":      {nil, time.Now(), spiffe.CheckNoCertificate},
		"no certificate":     {new(tls.ConnectionState), time.Now(), spiffe.CheckNoCertificate},
		"ended":              {connection(worker), ended, spiffe.CheckExpiry},
		nameAF:               {connection(dep.AF(t, workerA)), time.Now(), spiffe.CheckSubject},
		nameWorkload:         {connection(dep.Workload(t, workloadA)), time.Now(), spiffe.CheckSubject},
		nameServer:           {connection(dep.Server(t)), time.Now(), spiffe.CheckSubject},
		nameNoURI:            {connection(dep.Issue(t, nil)), time.Now(), spiffe.CheckCertificate},
		"another deployment": {connection(foreign), time.Now(), spiffe.CheckSubject},
	} {
		got, err := spiffe.WorkerAtRequest(row.state, dep.Domain, row.at)
		refused(t, err, row.want)

		if got != nobody {
			t.Errorf("%s: got %s", name, got)
		}
	}
}

// changing is a deployment whose certificates and bundle a test replaces.
type changing struct {
	trust          atomic.Pointer[spiffe.Bundle]
	server, worker atomic.Pointer[tls.Certificate]
}

func (c *changing) bundle() spiffe.Bundle { return *c.trust.Load() }

func (c *changing) use(tb testing.TB, authority *spiffetest.Authority) {
	tb.Helper()

	bundle := authority.Bundle(tb)
	c.trust.Store(&bundle)
	c.server.Store(authority.Server(tb))
	c.worker.Store(authority.Worker(tb, workerA))
}

// exchange opens a new connection, and checks that both sides show their present
// certificates.
func (c *changing) exchange(tb testing.TB, caller *http.Client, url string) {
	tb.Helper()
	caller.CloseIdleConnections()

	got, err := get(tb, caller, url)
	must(tb, err)

	server, worker := c.server.Load().Leaf.SerialNumber, c.worker.Load().Leaf.SerialNumber
	if got.state.PeerCertificates[0].SerialNumber.Cmp(server) != 0 ||
		got.worker != worker.String() {
		tb.Errorf("got the server %s and the worker %s",
			got.state.PeerCertificates[0].SerialNumber, got.worker)
	}
}

// A certificate and a bundle can change while a program runs.
func TestSourcesChange(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	next := spiffetest.NewAuthority(t, prodDomain)
	present := new(changing)
	present.use(t, dep.Authority)

	shown := func() (*tls.Certificate, error) { return present.server.Load(), nil }
	offered := func() (*tls.Certificate, error) { return present.worker.Load(), nil }
	served := serve(t, spiffe.WorkerAPIConfig(present.bundle, shown),
		func(writer http.ResponseWriter, request *http.Request) {
			writer.Header().Set(workerHeader, request.TLS.PeerCertificates[0].SerialNumber.String())
		})
	caller := client(t, spiffe.ClientConfig(present.bundle, offered))

	present.exchange(t, caller, served.url)
	present.server.Store(dep.Server(t))
	present.worker.Store(dep.Worker(t, workerA))
	present.exchange(t, caller, served.url)

	changed := next.Bundle(t)
	present.trust.Store(&changed)
	caller.CloseIdleConnections()

	_, err := get(t, caller, served.url)
	refused(t, err, spiffe.CheckCertificate)

	present.use(t, next)
	present.exchange(t, caller, served.url)
}

// A bundle that's zero accepts nobody.
func TestNoBundle(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	served := serve(t, spiffe.WorkloadAPIConfig(spiffetest.Source(dep.Server(t))),
		func(http.ResponseWriter, *http.Request) {})
	none := func() spiffe.Bundle {
		var zero spiffe.Bundle

		return zero
	}

	_, err := get(t, client(t, spiffe.ClientConfig(none, nil)), served.url)
	refused(t, err, spiffe.CheckCertificate)

	// The refusal keeps why the library refused.
	if !errors.Is(err, spiffe.ErrBundle) {
		t.Errorf("got %v", err)
	}
}

// refusesOldClient dials a server with a client that the change makes too old, and
// without the client's own checks, which would hide the server's.
func refusesOldClient(t *testing.T, dep deployment, config *tls.Config, change func(*tls.Config)) {
	t.Helper()

	served := serve(
		t,
		config,
		func(http.ResponseWriter, *http.Request) { t.Error("it got through") },
	)
	caller := spiffe.ClientConfig(dep.Trust(t), nil)
	change(caller)
	caller.VerifyConnection = nil

	dialer := new(tls.Dialer)
	dialer.Config = caller

	connection, err := dialer.DialContext(
		t.Context(), "tcp", strings.TrimPrefix(served.url, "https://"),
	)
	if err != nil {
		return
	}
	defer func() { _ = connection.Close() }()

	// TLS 1.3 tells a client of a refusal only after its handshake.
	_ = connection.SetDeadline(time.Now().Add(time.Minute))

	_, err = connection.Read(make([]byte, 1))
	if err == nil {
		t.Error("the server took the connection")
	}
}

// Both sides of each API speak TLS 1.3 and HTTP/2, and nothing else.
func TestServersRefuseOtherProtocols(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	server := spiffetest.Source(dep.Server(t))

	for name, change := range map[string]func(*tls.Config){
		"no protocol": func(c *tls.Config) { c.NextProtos = nil },
		"TLS 1.2": func(c *tls.Config) {
			c.MinVersion, c.MaxVersion = tls.VersionTLS12, tls.VersionTLS12
		},
	} {
		t.Run("worker API refuses "+name, func(t *testing.T) {
			t.Parallel()
			refusesOldClient(t, dep, spiffe.WorkerAPIConfig(dep.Trust(t), server), change)
		})
		t.Run("af API refuses "+name, func(t *testing.T) {
			t.Parallel()
			refusesOldClient(t, dep, spiffe.AFAPIConfig(dep.Trust(t), server), change)
		})
		t.Run("workload API refuses "+name, func(t *testing.T) {
			t.Parallel()
			refusesOldClient(t, dep, spiffe.WorkloadAPIConfig(server), change)
		})
	}
}

func TestClientRefusesAServerWithoutHTTP2(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	config := new(tls.Config)
	config.MinVersion = tls.VersionTLS13
	config.Certificates = []tls.Certificate{*dep.Server(t)}
	listener := tls.NewListener(listen(t), config)
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		accepted, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = accepted.Close() }()

		_, _ = accepted.Read(make([]byte, 1))
	}()

	dialer := new(tls.Dialer)
	dialer.Config = spiffe.ClientConfig(dep.Trust(t), nil)

	connection, err := dialer.DialContext(t.Context(), "tcp", listener.Addr().String())
	if err == nil {
		_ = connection.Close()
	}

	refused(t, err, spiffe.CheckProtocol)
}

var errNoCertificateYet = errors.New("no certificate yet")

// A source that has no certificate yet fails the handshake that asks for it.
func TestSourceFails(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	caller := client(t, spiffe.ClientConfig(dep.Trust(t),
		func() (*tls.Certificate, error) { return nil, errNoCertificateYet }))

	// The workload API never requests one, so the source isn't even asked.
	workload := serve(t, spiffe.WorkloadAPIConfig(spiffetest.Source(dep.Server(t))),
		func(http.ResponseWriter, *http.Request) {})
	_, err := get(t, caller, workload.url)
	must(t, err)

	asked := workerAPI(t, dep, func(http.ResponseWriter, *http.Request) {})

	_, err = get(t, caller, asked.url)
	if !errors.Is(err, errNoCertificateYet) {
		t.Errorf("got %v", err)
	}
}

// A rule has no space, comma or underscore.
func TestRefusalRule(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		check spiffe.Check
		want  string
	}{
		{spiffe.CheckVerification, "signature-expiry-or-audience"},
		{spiffe.CheckVouchedAt, "vouched-at"},
		{spiffe.CheckSubject, "subject"},
	} {
		refusal := new(spiffe.RefusalError)
		refusal.Check = row.check

		if got := refusal.Rule(); got != row.want {
			t.Errorf("%s: %q, want %q", row.check, got, row.want)
		}
	}
}
