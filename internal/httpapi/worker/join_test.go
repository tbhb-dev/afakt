// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/worker"
	"go.tbhb.dev/afakt/internal/modules/identity"
	api "go.tbhb.dev/afakt/sdk/go/worker"
)

func TestJoinAnswersWithTheWorkerAndItsBundle(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	key, csr := world.lasting(), world.request()
	got := world.send(
		client(t, server, nil),
		http.MethodPost,
		server.URL+"/v1/join",
		joinBody(
			"studio",
			key,
			csr,
			world.statement(joinID, key, csr),
		),
		"Bearer "+world.joinToken(),
	)

	var answer api.JoinAnswer

	must(t, json.Unmarshal(got.body, &answer))

	shown := answer.Worker
	if got.status != http.StatusCreated || shown.Name != "studio" ||
		shown.Labels["os"] != "linux" ||
		shown.Status.Version != serverVer ||
		shown.Status.ReportedAt != "" ||
		shown.Status.Conditions[0].Status != "Unknown" ||
		string(answer.TrustBundle) != "[secret]" &&
			!strings.Contains(string(got.body), bundleText) {
		t.Errorf("got %s: %s", got, got.body)
	}

	if signedID(t, got.body) != "/worker/"+shown.Id {
		t.Errorf("the certificate is for %s, not for %s", signedID(t, got.body), shown.Id)
	}
}

// Whatever the certificate request and the name say, the ID is the proof's.
func TestCertificateIsAlwaysForTheProof(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	old := world.known(oldWorker)
	victim := "worker_01jvvvvvvvvvvvvvvvvvvvvvvv"
	world.known(victim)

	record := world.workers[victim]
	record.Name = "victim"
	world.workers[victim] = record

	claims := []string{trustDomain + "/worker/" + victim, trustDomain + "/server"}

	key, csr := world.lasting(), world.request(claims...)
	got := world.send(
		client(t, server, nil),
		http.MethodPost,
		server.URL+"/v1/join",
		joinBody(
			"studio",
			key,
			csr,
			world.statement(joinID, key, csr),
		),
		"Bearer "+world.joinToken(),
	)

	if id := signedID(t, got.body); id != "/worker/worker_01j00000000000000000000001" {
		t.Errorf("join signed %s", id)
	}

	csr = world.request(claims...)
	body := renewal(csr.text)

	for name, got := range map[string]answer{
		"certificate": world.send(client(t, server, world.identity("/worker/"+oldWorker)), http.MethodPost,
			server.URL+"/v1/token", body),
		"statement": world.send(client(t, server, nil), http.MethodPost, server.URL+"/v1/token", body,
			"Bearer "+world.statement(oldWorker, old, csr)),
	} {
		if id := signedID(t, got.body); id != "/worker/"+oldWorker {
			t.Errorf("renewal by %s signed %s", name, id)
		}
	}
}

// A removed worker gets nothing more, also on a connection that was open.
func TestRemovedWorker(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	old := world.known(oldWorker)
	held := client(t, server, world.identity("/worker/"+oldWorker))

	if got := world.send(
		held,
		http.MethodGet,
		server.URL+"/v1/whoami",
		nil,
	); got.status != http.StatusOK {
		t.Fatalf("before the removal: %s", got)
	}

	world.removed[oldWorker] = true
	csr := world.request()
	body := renewal(csr.text)

	for _, test := range []struct {
		name string
		got  answer
	}{
		{"whoami on the open connection", world.send(held, http.MethodGet, server.URL+"/v1/whoami", nil)},
		{"renewal on the open connection", world.send(held, http.MethodPost, server.URL+"/v1/token", body)},
		{"renewal by the lasting key", world.send(client(t, server, nil), http.MethodPost,
			server.URL+"/v1/token", body, "Bearer "+world.statement(oldWorker, old, csr))},
	} {
		if test.got.String() != "403 WorkerRemoved" {
			t.Errorf("%s: got %s", test.name, test.got)
		}

		if strings.Contains(test.name, "open") && !test.got.reused {
			t.Errorf("%s: it opened a new connection", test.name)
		}
	}

	if len(world.signed) > 0 {
		t.Errorf("signed %v for a removed worker", world.signed)
	}
}

// A certificate that ends while its connection is open ends the requests.
func TestCertificateEndsOnAnOpenConnection(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	world.known(oldWorker)
	held := client(t, server, world.identity("/worker/"+oldWorker))

	if got := world.send(
		held,
		http.MethodGet,
		server.URL+"/v1/whoami",
		nil,
	); got.status != http.StatusOK {
		t.Fatalf("before the end: %s", got)
	}

	world.advance(2 * time.Hour)

	body := renewal(world.request().text)

	for name, got := range map[string]answer{
		"whoami":  world.send(held, http.MethodGet, server.URL+"/v1/whoami", nil),
		"renewal": world.send(held, http.MethodPost, server.URL+"/v1/token", body),
	} {
		if got.String() != "401 InvalidCertificate" || !got.reused {
			t.Errorf("%s: got %s, on an open connection: %t", name, got, got.reused)
		}
	}

	if len(world.signed) > 0 {
		t.Errorf("signed %v after the end", world.signed)
	}
}

// A join whose signing fails works with the same request again.
func TestJoinAgainAfterTheSigningFailed(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	using := client(t, server, nil)
	key, csr := world.lasting(), world.request()
	body := joinBody("studio", key, csr, world.statement(joinID, key, csr))
	authorization := "Bearer " + world.joinToken()
	world.failSigning = 1

	failed := world.send(using, http.MethodPost, server.URL+"/v1/join", body, authorization)
	if failed.String() != "503 SigningFailed" {
		t.Fatalf("got %s: %s", failed, failed.body)
	}

	again := world.send(using, http.MethodPost, server.URL+"/v1/join", body, authorization)
	if again.status != http.StatusCreated || world.created != 1 || len(world.signed) != 1 {
		t.Fatalf("got %s with %d workers and %v signed", again, world.created, world.signed)
	}

	other := world.lasting()
	got := world.send(using, http.MethodPost, server.URL+"/v1/join",
		joinBody("other", other, csr, world.statement(joinID, other, csr)), authorization)

	if got.String() != "401 WorkerTokenUsed" {
		t.Errorf("with another key: got %s", got)
	}

	world.noSecrets()
}

func TestRefusalsOfTheRecords(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	using := client(t, server, nil)
	old := world.known(oldWorker)
	key, csr := world.lasting(), world.request()
	authorization := "Bearer " + world.joinToken()
	statement := world.statement(joinID, key, csr)

	got := world.send(using, http.MethodPost, server.URL+"/v1/join",
		joinBody("old", key, csr, statement), authorization)
	if got.String() != "409 NameInUse" {
		t.Errorf("a name in use: got %s", got)
	}

	// The token wasn't used up, and then the worker is removed.
	got = world.send(using, http.MethodPost, server.URL+"/v1/join",
		joinBody("studio", key, csr, statement), authorization)
	if got.status != http.StatusCreated {
		t.Fatalf("another name: got %s", got)
	}

	world.removed["worker_01j00000000000000000000001"] = true

	got = world.send(using, http.MethodPost, server.URL+"/v1/join",
		joinBody("studio", key, csr, statement), authorization)
	if got.String() != "403 WorkerRemoved" {
		t.Errorf("a removed worker joins again: got %s", got)
	}

	// Workers that the records never had.
	stranger := "worker_01jsssssssssssssssssssssss"
	body := renewal(csr.text)
	got = world.send(using, http.MethodPost, server.URL+"/v1/token", body,
		"Bearer "+world.statement(stranger, old, csr))

	if got.String() != noStatement {
		t.Errorf("a stranger's statement: got %s", got)
	}

	got = world.send(client(t, server, world.identity("/worker/"+stranger)), http.MethodGet,
		server.URL+"/v1/whoami", nil)
	if got.String() != "401 InvalidCertificate" {
		t.Errorf("a stranger's certificate: got %s", got)
	}

	// A statement that another key signed.
	got = world.send(using, http.MethodPost, server.URL+"/v1/token", body,
		"Bearer "+world.statement(oldWorker, key, csr))
	if got.String() != noStatement {
		t.Errorf("another key's statement: got %s", got)
	}

	// A stored key that nobody can read is the server's failure.
	world.keys[oldWorker] = []byte("no key")
	got = world.send(using, http.MethodPost, server.URL+"/v1/token", body,
		"Bearer "+world.statement(oldWorker, old, csr))

	if got.String() != "500 InternalError" {
		t.Errorf("a broken stored key: got %s", got)
	}

	world.noSecrets()
}

// sentSecrets is what a test of secrets sends.
type sentSecrets struct {
	*stand

	server                    *httptest.Server
	using                     *http.Client
	token, statement, renewal string
	csr                       request
	key                       lasting
	broken                    string // The certificate request with a changed signature.
	good                      api.JoinRequest
}

func newSecrets(t *testing.T) *sentSecrets {
	t.Helper()

	world := newStand(t)
	server := world.serve(world.deps())
	old := world.known(oldWorker)
	key, csr := world.lasting(), world.request()
	sent := &sentSecrets{
		stand:     world,
		server:    server,
		using:     client(t, server, nil),
		key:       key,
		csr:       csr,
		token:     world.joinToken(),
		statement: world.statement(joinID, key, csr),
		renewal: world.statement(
			oldWorker,
			old,
			csr,
		),
		broken: "",
		good:   joinBody("studio", key, csr, ""),
	}
	sent.good.Statement = sent.statement

	lines := strings.Split(csr.text, "\n")
	lines[len(lines)-3] = "AAAA" + lines[len(lines)-3][4:]
	sent.broken = strings.Join(lines, "\n")

	return sent
}

type badJoin struct {
	name, want    string
	body          any
	authorization []string
}

func (s *sentSecrets) tampered(change func(*api.JoinRequest)) api.JoinRequest {
	body := s.good
	change(&body)

	return body
}

// badForms are joins whose bodies don't have their form.
func (s *sentSecrets) badForms() []badJoin {
	text, err := json.Marshal(s.good)
	if err != nil || len(text) == 0 {
		s.t.Fatal(err)

		return nil
	}

	bearer := []string{"Bearer " + s.token}
	change := func(name string, change func(*api.JoinRequest)) badJoin {
		return badJoin{
			name:          name,
			want:          badRequest,
			body:          s.tampered(change),
			authorization: bearer,
		}
	}
	raw := func(name string, body []byte) badJoin {
		return badJoin{name: name, want: badRequest, body: body, authorization: bearer}
	}

	return []badJoin{
		raw("not JSON", text[:len(text)-1]),
		raw("an empty body", nil),
		raw("a member too many", append([]byte(`{"more":1,`), text[1:]...)),
		raw("over 64 KiB", append(bytes.Repeat([]byte(" "), 64<<10), text...)),
		change("no request", func(b *api.JoinRequest) { b.CertificateRequest = s.token }),
		change(
			"text before the request",
			func(b *api.JoinRequest) { b.CertificateRequest = "x\n" + s.csr.text },
		),
		change("text after the request", func(b *api.JoinRequest) { b.CertificateRequest += "x" }),
		change("a request that isn't one", func(b *api.JoinRequest) {
			b.CertificateRequest = strings.ReplaceAll(
				s.key.text,
				"PUBLIC KEY",
				"CERTIFICATE REQUEST",
			)
		}),
		change("a changed request", func(b *api.JoinRequest) { b.CertificateRequest = s.broken }),
		change("no key", func(b *api.JoinRequest) { b.LastingKey = s.token }),
		change("a key that isn't one", func(b *api.JoinRequest) {
			b.LastingKey = strings.ReplaceAll(s.csr.text, "CERTIFICATE REQUEST", "PUBLIC KEY")
		}),
	}
}

// badProofs are joins with a token or a statement that isn't one.
func (s *sentSecrets) badProofs() []badJoin {
	long := "head." + strings.Repeat("a", 4<<10) + ".signature"
	s.secret = append(s.secret, long[:64])

	token := func(name string, authorization ...string) badJoin {
		return badJoin{name: name, want: refusedBearer, body: s.good, authorization: authorization}
	}
	statement := func(name, text string) badJoin {
		return badJoin{
			name: name, want: noStatement, authorization: []string{"Bearer " + s.token},
			body: s.tampered(func(b *api.JoinRequest) { b.Statement = text }),
		}
	}

	return []badJoin{
		token("two headers", "Bearer "+s.token, "Bearer "+s.token),
		token("no Bearer", s.token),
		token("a long token", "Bearer "+long),
		token("a token in two parts", "Bearer a.b"),
		token("an unknown token", "Bearer "+s.token+"x"),
		statement("a statement in two parts", "a.b"),
		statement("an unknown statement", s.statement+"x"),
	}
}

// No answer and no log quotes what came in.
func TestNoSecretInAnAnswerOrTheLog(t *testing.T) {
	t.Parallel()

	sent := newSecrets(t)

	for _, test := range append(sent.badForms(), sent.badProofs()...) {
		got := sent.send(sent.using, http.MethodPost, sent.server.URL+"/v1/join", test.body,
			test.authorization...)
		if got.String() != test.want {
			t.Errorf("%s: got %s, want %s", test.name, got, test.want)
		}
	}

	sent.renewalsWithBadBodies()

	if sent.created > 0 || len(sent.signed) > 0 {
		t.Errorf("created %d workers and signed %v", sent.created, sent.signed)
	}

	sent.noSecrets()
}

// Also a check that fails for a reason of its own, and quotes what it got in its
// error, leaves the proof out of the answer and the log.
func TestNoSecretFromABrokenCheck(t *testing.T) {
	t.Parallel()

	sent := newSecrets(t)
	sent.broken = ""
	sent.stand.broken = fmt.Errorf(
		"%w on %s, %s and %s",
		errBroken,
		sent.token,
		sent.statement,
		sent.renewal,
	)
	address := sent.server.URL

	for name, got := range map[string]answer{
		"token": sent.send(sent.using, http.MethodPost, address+"/v1/join", sent.good, "Bearer "+sent.token),
		"statement": sent.send(sent.using, http.MethodPost, address+"/v1/token", renewal(sent.csr.text),
			"Bearer "+sent.renewal),
		"certificate": sent.send(client(t, sent.server, sent.identity("/worker/"+oldWorker)),
			http.MethodGet, address+"/v1/whoami", nil),
	} {
		if got.String() != "500 InternalError" {
			t.Errorf("a broken check of the %s: got %s", name, got)
		}
	}

	sent.noSecrets()
}

// A request that the authority refuses is the sender's mistake, and no 503.
func TestAuthorityRefusesTheRequest(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	world.known(oldWorker)
	world.refuseRequest = identity.ErrRequest
	got := world.send(client(t, server, world.identity("/worker/"+oldWorker)), http.MethodPost,
		server.URL+"/v1/token", renewal(world.request().text))

	if got.String() != badRequest {
		t.Errorf("got %s", got)
	}
}

// renewalsWithBadBodies sends renewals whose bodies no proof makes good.
func (s *sentSecrets) renewalsWithBadBodies() {
	s.t.Helper()

	for name, body := range map[string]any{
		"no request in the renewal":  renewal(s.token),
		"a changed request":          renewal(s.broken),
		"a member too many in renew": []byte(`{"certificateRequest":"x","more":"` + s.token + `"}`),
	} {
		address := s.server.URL + "/v1/token"

		got := s.send(s.using, http.MethodPost, address, body, "Bearer "+s.renewal)
		if got.status != http.StatusBadRequest && got.status != http.StatusUnauthorized {
			s.t.Errorf("%s: got %s", name, got)
		}

		certified := client(s.t, s.server, s.identity("/worker/"+oldWorker))

		got = s.send(certified, http.MethodPost, address, body)
		if got.String() != badRequest {
			s.t.Errorf("%s by certificate: got %s", name, got)
		}
	}
}

// Without their dependencies, the routes to join don't exist, and today's do.
func TestRoutesNeedTheirDependencies(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(nil)
	using := client(t, server, nil)

	for _, test := range []struct {
		method, path string
		exists       bool
	}{
		{http.MethodPost, "/v1/join", false},
		{http.MethodPost, "/v1/token", false},
		{http.MethodGet, "/v1/whoami", false},
		{http.MethodPost, "/v1/worker-reports", true},
		// The worker API never has the routes for tokens.
		{http.MethodPost, "/api/v1/worker-tokens", false},
	} {
		got := world.send(using, test.method, server.URL+test.path, []byte(`{}`))
		if (got.status != http.StatusNotFound) != test.exists {
			t.Errorf("%s %s: got %s", test.method, test.path, got)
		}
	}

	for _, join := range []*worker.Join{
		new(worker.Join), {Records: world, Authority: world, Proofs: world, Now: world.clock, Version: ""},
	} {
		_, err := worker.NewHandler(worker.Deps{
			Workloads: unused{Workloads: nil}, Log: slog.New(slog.DiscardHandler), Join: join,
		})
		if err == nil {
			t.Errorf("a handler with %+v", join)
		}
	}
}

// The server of the program tells every cache to keep no answer.
func TestNoCacheKeepsACertificate(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	address := listen(t, world.mux(worker.Deps{
		Workloads: unused{Workloads: nil}, Log: slog.New(slog.DiscardHandler), Join: world.deps(),
	}))
	transport := new(http.Transport)
	transport.DisableKeepAlives = true
	using := new(http.Client)
	using.Transport = transport
	key, csr := world.lasting(), world.request()
	old := world.known(oldWorker)
	joined := world.send(
		using,
		http.MethodPost,
		address+"/v1/join",
		joinBody(
			"studio",
			key,
			csr,
			world.statement(joinID, key, csr),
		),
		"Bearer "+world.joinToken(),
	)
	renewed := world.send(
		using,
		http.MethodPost,
		address+"/v1/token",
		map[string]string{
			"certificateRequest": csr.text,
		},
		"Bearer "+world.statement(oldWorker, old, csr),
	)

	for _, got := range []answer{joined, renewed} {
		if got.status >= http.StatusBadRequest ||
			!slices.Equal(got.header["Cache-Control"], []string{"no-store"}) {
			t.Errorf("got %s with Cache-Control %q", got, got.header["Cache-Control"])
		}
	}
}
