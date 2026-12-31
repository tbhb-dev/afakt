// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/worker"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	api "go.tbhb.dev/afakt/sdk/go/worker"
)

// joined joins a worker, and returns its ID and lasting key.
func (s *stand) joined(using *http.Client, address, name string) (string, lasting) {
	s.t.Helper()

	id := "token-of-" + name
	key, csr := s.lasting(), s.request()
	got := s.send(using, http.MethodPost, address+"/v1/join",
		joinBody(name, key, csr, s.statement(id, key, csr)), "Bearer "+s.joinToken(id))

	if got.status != http.StatusCreated {
		s.t.Fatalf("join: %s: %s", got, got.body)
	}

	var answer api.JoinAnswer

	must(s.t, json.Unmarshal(got.body, &answer))

	return answer.Worker.Id, key
}

func TestJoinAnswersWithTheWorkerAndItsBundle(t *testing.T) {
	t.Parallel()

	s := newStand(t)
	server := s.serve(s.deps())
	key, csr := s.lasting(), s.request()
	got := s.send(client(t, server, nil), http.MethodPost, server.URL+"/v1/join",
		joinBody("studio", key, csr, s.statement("join-id", key, csr)), "Bearer "+s.joinToken("join-id"))

	var answer api.JoinAnswer

	must(t, json.Unmarshal(got.body, &answer))

	shown := answer.Worker
	if got.status != http.StatusCreated || shown.Name != "studio" || shown.Labels["os"] != "linux" ||
		shown.Status.Version != serverVer || shown.Status.ReportedAt != "" ||
		shown.Status.Conditions[0].Status != "Unknown" || string(answer.TrustBundle) != "[secret]" &&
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

	s := newStand(t)
	server := s.serve(s.deps())
	old := s.known(oldWorker)
	victim := "worker_01jvvvvvvvvvvvvvvvvvvvvvvv"
	s.known(victim)

	record := s.workers[victim]
	record.Name = "victim"
	s.workers[victim] = record

	claims := []string{trustDomain + "/worker/" + victim, trustDomain + "/server"}

	key, csr := s.lasting(), s.request(claims...)
	got := s.send(client(t, server, nil), http.MethodPost, server.URL+"/v1/join",
		joinBody("studio", key, csr, s.statement("join-id", key, csr)), "Bearer "+s.joinToken("join-id"))

	if id := signedID(t, got.body); id != "/worker/worker_01j00000000000000000000001" {
		t.Errorf("join signed %s", id)
	}

	csr = s.request(claims...)
	body := map[string]string{"certificateRequest": csr.text}

	for name, got := range map[string]answer{
		"certificate": s.send(client(t, server, s.identity("/worker/"+oldWorker)), http.MethodPost,
			server.URL+"/v1/token", body),
		"statement": s.send(client(t, server, nil), http.MethodPost, server.URL+"/v1/token", body,
			"Bearer "+s.statement(oldWorker, old, csr)),
	} {
		if id := signedID(t, got.body); id != "/worker/"+oldWorker {
			t.Errorf("renewal by %s signed %s", name, id)
		}
	}
}

// A removed worker gets nothing more, also on a connection that was open.
func TestRemovedWorker(t *testing.T) {
	t.Parallel()

	s := newStand(t)
	server := s.serve(s.deps())
	old := s.known(oldWorker)
	held := client(t, server, s.identity("/worker/"+oldWorker))

	if got := s.send(held, http.MethodGet, server.URL+"/v1/whoami", nil); got.status != http.StatusOK {
		t.Fatalf("before the removal: %s", got)
	}

	s.removed[oldWorker] = true
	csr := s.request()
	body := map[string]string{"certificateRequest": csr.text}

	for _, test := range []struct {
		name string
		got  answer
	}{
		{"whoami on the open connection", s.send(held, http.MethodGet, server.URL+"/v1/whoami", nil)},
		{"renewal on the open connection", s.send(held, http.MethodPost, server.URL+"/v1/token", body)},
		{"renewal by the lasting key", s.send(client(t, server, nil), http.MethodPost,
			server.URL+"/v1/token", body, "Bearer "+s.statement(oldWorker, old, csr))},
	} {
		if test.got.String() != "403 WorkerRemoved" {
			t.Errorf("%s: got %s", test.name, test.got)
		}

		if strings.Contains(test.name, "open") && !test.got.reused {
			t.Errorf("%s: it opened a new connection", test.name)
		}
	}

	if len(s.signed) > 0 {
		t.Errorf("signed %v for a removed worker", s.signed)
	}
}

// A certificate that ends while its connection is open ends the requests.
func TestCertificateEndsOnAnOpenConnection(t *testing.T) {
	t.Parallel()

	s := newStand(t)
	server := s.serve(s.deps())
	s.known(oldWorker)
	held := client(t, server, s.identity("/worker/"+oldWorker))

	if got := s.send(held, http.MethodGet, server.URL+"/v1/whoami", nil); got.status != http.StatusOK {
		t.Fatalf("before the end: %s", got)
	}

	s.advance(2 * time.Hour)

	body := map[string]string{"certificateRequest": s.request().text}

	for name, got := range map[string]answer{
		"whoami":  s.send(held, http.MethodGet, server.URL+"/v1/whoami", nil),
		"renewal": s.send(held, http.MethodPost, server.URL+"/v1/token", body),
	} {
		if got.String() != "401 InvalidCertificate" || !got.reused {
			t.Errorf("%s: got %s, on an open connection: %t", name, got, got.reused)
		}
	}

	if len(s.signed) > 0 {
		t.Errorf("signed %v after the end", s.signed)
	}
}

// A join whose signing fails works with the same request again.
func TestJoinAgainAfterTheSigningFailed(t *testing.T) {
	t.Parallel()

	s := newStand(t)
	server := s.serve(s.deps())
	using := client(t, server, nil)
	key, csr := s.lasting(), s.request()
	body := joinBody("studio", key, csr, s.statement("join-id", key, csr))
	authorization := "Bearer " + s.joinToken("join-id")
	s.failSigning = 1

	failed := s.send(using, http.MethodPost, server.URL+"/v1/join", body, authorization)
	if failed.String() != "503 SigningFailed" {
		t.Fatalf("got %s: %s", failed, failed.body)
	}

	again := s.send(using, http.MethodPost, server.URL+"/v1/join", body, authorization)
	if again.status != http.StatusCreated || s.created != 1 || len(s.signed) != 1 {
		t.Fatalf("got %s with %d workers and %v signed", again, s.created, s.signed)
	}

	other := s.lasting()
	got := s.send(using, http.MethodPost, server.URL+"/v1/join",
		joinBody("other", other, csr, s.statement("join-id", other, csr)), authorization)

	if got.String() != "401 WorkerTokenUsed" {
		t.Errorf("with another key: got %s", got)
	}

	s.noSecrets()
}

func TestRefusalsOfTheRecords(t *testing.T) {
	t.Parallel()

	s := newStand(t)
	server := s.serve(s.deps())
	using := client(t, server, nil)
	old := s.known(oldWorker)
	key, csr := s.lasting(), s.request()
	authorization := "Bearer " + s.joinToken("join-id")
	statement := s.statement("join-id", key, csr)

	got := s.send(using, http.MethodPost, server.URL+"/v1/join",
		joinBody("old", key, csr, statement), authorization)
	if got.String() != "409 NameInUse" {
		t.Errorf("a name in use: got %s", got)
	}

	// The token wasn't used up, and then the worker is removed.
	got = s.send(using, http.MethodPost, server.URL+"/v1/join",
		joinBody("studio", key, csr, statement), authorization)
	if got.status != http.StatusCreated {
		t.Fatalf("another name: got %s", got)
	}

	s.removed["worker_01j00000000000000000000001"] = true

	got = s.send(using, http.MethodPost, server.URL+"/v1/join",
		joinBody("studio", key, csr, statement), authorization)
	if got.String() != "403 WorkerRemoved" {
		t.Errorf("a removed worker joins again: got %s", got)
	}

	// Workers that the records never had.
	stranger := "worker_01jsssssssssssssssssssssss"
	body := map[string]string{"certificateRequest": csr.text}
	got = s.send(using, http.MethodPost, server.URL+"/v1/token", body,
		"Bearer "+s.statement(stranger, old, csr))

	if got.String() != "401 InvalidStatement" {
		t.Errorf("a stranger's statement: got %s", got)
	}

	got = s.send(client(t, server, s.identity("/worker/"+stranger)), http.MethodGet,
		server.URL+"/v1/whoami", nil)
	if got.String() != "401 InvalidCertificate" {
		t.Errorf("a stranger's certificate: got %s", got)
	}

	// A statement that another key signed.
	got = s.send(using, http.MethodPost, server.URL+"/v1/token", body,
		"Bearer "+s.statement(oldWorker, key, csr))
	if got.String() != "401 InvalidStatement" {
		t.Errorf("another key's statement: got %s", got)
	}

	// A stored key that nobody can read is the server's failure.
	s.keys[oldWorker] = []byte("no key")
	got = s.send(using, http.MethodPost, server.URL+"/v1/token", body,
		"Bearer "+s.statement(oldWorker, old, csr))

	if got.String() != "500 InternalError" {
		t.Errorf("a broken stored key: got %s", got)
	}

	s.noSecrets()
}

// No answer and no log quotes what came in, also when the parts behind the
// handler do in their errors.
func TestNoSecretInAnAnswerOrTheLog(t *testing.T) {
	t.Parallel()

	s := newStand(t)
	server := s.serve(s.deps())
	using := client(t, server, nil)
	old := s.known(oldWorker)
	key, csr := s.lasting(), s.request()
	token := s.joinToken("join-id")
	statement := s.statement("join-id", key, csr)
	renewal := s.statement(oldWorker, old, csr)
	good := joinBody("studio", key, csr, statement)

	long := "head." + strings.Repeat("a", 4<<10) + ".signature"
	s.secret = append(s.secret, long[:64])

	tampered := func(change func(*api.JoinRequest)) api.JoinRequest {
		body := good
		change(&body)

		return body
	}
	text, err := json.Marshal(good)
	if err != nil || len(text) == 0 {
		t.Fatal(err)

		return
	}

	lines := strings.Split(csr.text, "\n")
	lines[len(lines)-3] = "AAAA" + lines[len(lines)-3][4:]
	broken := strings.Join(lines, "\n")

	for _, test := range []struct {
		name, want    string
		body          any
		authorization []string
	}{
		{"not JSON", "400 InvalidRequest", text[:len(text)-1], []string{"Bearer " + token}},
		{"an empty body", "400 InvalidRequest", nil, []string{"Bearer " + token}},
		{"a member too many", "400 InvalidRequest",
			append([]byte(`{"more":1,`), text[1:]...), []string{"Bearer " + token}},
		{"over 64 KiB", "400 InvalidRequest",
			append(bytes.Repeat([]byte(" "), 64<<10), text...), []string{"Bearer " + token}},
		{"no request", "400 InvalidRequest",
			tampered(func(b *api.JoinRequest) { b.CertificateRequest = token }), []string{"Bearer " + token}},
		{"text before the request", "400 InvalidRequest",
			tampered(func(b *api.JoinRequest) { b.CertificateRequest = "x\n" + csr.text }),
			[]string{"Bearer " + token}},
		{"text after the request", "400 InvalidRequest",
			tampered(func(b *api.JoinRequest) { b.CertificateRequest += "x" }), []string{"Bearer " + token}},
		{"a request that isn't one", "400 InvalidRequest",
			tampered(func(b *api.JoinRequest) {
				b.CertificateRequest = strings.ReplaceAll(key.text, "PUBLIC KEY", "CERTIFICATE REQUEST")
			}), []string{"Bearer " + token}},
		{"a changed request", "400 InvalidRequest",
			tampered(func(b *api.JoinRequest) { b.CertificateRequest = broken }), []string{"Bearer " + token}},
		{"no key", "400 InvalidRequest",
			tampered(func(b *api.JoinRequest) { b.LastingKey = token }), []string{"Bearer " + token}},
		{"a key that isn't one", "400 InvalidRequest",
			tampered(func(b *api.JoinRequest) {
				b.LastingKey = strings.ReplaceAll(csr.text, "CERTIFICATE REQUEST", "PUBLIC KEY")
			}), []string{"Bearer " + token}},
		{"two headers", "401 InvalidToken", good, []string{"Bearer " + token, "Bearer " + token}},
		{"no Bearer", "401 InvalidToken", good, []string{token}},
		{"a long token", "401 InvalidToken", good, []string{"Bearer " + long}},
		{"a token in two parts", "401 InvalidToken", good, []string{"Bearer a.b"}},
		{"an unknown token", "401 InvalidToken", good, []string{"Bearer " + token + "x"}},
		{"a statement in two parts", "401 InvalidStatement",
			tampered(func(b *api.JoinRequest) { b.Statement = "a.b" }), []string{"Bearer " + token}},
		{"an unknown statement", "401 InvalidStatement",
			tampered(func(b *api.JoinRequest) { b.Statement = statement + "x" }), []string{"Bearer " + token}},
	} {
		got := s.send(using, http.MethodPost, server.URL+"/v1/join", test.body, test.authorization...)
		if got.String() != test.want {
			t.Errorf("%s: got %s, want %s", test.name, got, test.want)
		}
	}

	for name, body := range map[string]any{
		"no request in the renewal":  map[string]string{"certificateRequest": token},
		"a changed request":          map[string]string{"certificateRequest": broken},
		"a member too many in renew": map[string]string{"certificateRequest": csr.text, "more": token},
	} {
		got := s.send(using, http.MethodPost, server.URL+"/v1/token", body, "Bearer "+renewal)
		if got.status != http.StatusBadRequest && got.status != http.StatusUnauthorized {
			t.Errorf("%s: got %s", name, got)
		}

		got = s.send(client(t, server, s.identity("/worker/"+oldWorker)), http.MethodPost,
			server.URL+"/v1/token", body)
		if got.String() != "400 InvalidRequest" {
			t.Errorf("%s by certificate: got %s", name, got)
		}
	}

	// A check that fails for a reason of its own, and quotes what it got.
	s.broken = fmt.Errorf("%w on %s, %s and %s", errBroken, token, statement, renewal)

	renewalBody := map[string]string{"certificateRequest": csr.text}

	for name, got := range map[string]answer{
		"token":     s.send(using, http.MethodPost, server.URL+"/v1/join", good, "Bearer "+token),
		"statement": s.send(using, http.MethodPost, server.URL+"/v1/token", renewalBody, "Bearer "+renewal),
		"certificate": s.send(client(t, server, s.identity("/worker/"+oldWorker)), http.MethodGet,
			server.URL+"/v1/whoami", nil),
	} {
		if got.String() != "500 InternalError" {
			t.Errorf("a broken check of the %s: got %s", name, got)
		}
	}

	if s.created > 0 || len(s.signed) > 0 {
		t.Errorf("created %d workers and signed %v", s.created, s.signed)
	}

	s.noSecrets()
}

// Without their dependencies, the routes to join don't exist, and today's do.
func TestRoutesNeedTheirDependencies(t *testing.T) {
	t.Parallel()

	s := newStand(t)
	server := s.serve(nil)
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
		got := s.send(using, test.method, server.URL+test.path, []byte(`{}`))
		if (got.status != http.StatusNotFound) != test.exists {
			t.Errorf("%s %s: got %s", test.method, test.path, got)
		}
	}

	for _, join := range []*worker.Join{
		{}, {Records: s, Authority: s, Proofs: s, Now: s.clock},
	} {
		_, err := worker.NewHandler(worker.Deps{
			Workloads: unused{}, Log: slog.New(slog.DiscardHandler), Join: join,
		})
		if err == nil {
			t.Errorf("a handler with %+v", join)
		}
	}
}

// The server of the program tells every cache to keep no answer.
func TestNoCacheKeepsACertificate(t *testing.T) {
	t.Parallel()

	s := newStand(t)
	mux := s.mux(worker.Deps{Workloads: unused{}, Log: slog.New(slog.DiscardHandler), Join: s.deps()})
	logs := &logBuffer{}
	server := httpserver.New(slog.New(slog.NewTextHandler(logs, nil)), mux, httpserver.Options{
		Addresses: []string{"127.0.0.1:0"},
		Caller:    func(*http.Request) (httpserver.Caller, bool) { return httpserver.Caller{}, true },
	})
	must(t, server.Start(t.Context()))

	done := make(chan error, 1)

	go func() { done <- server.Run(t.Context()) }()

	t.Cleanup(func() {
		if err := <-done; err != nil && !errors.Is(err, io.EOF) {
			t.Error(err)
		}
	})

	listening := regexp.MustCompile(`address=(127\.0\.0\.1:\d+)`)

	var found []string

	for deadline := time.After(10 * time.Second); found == nil; found = listening.FindStringSubmatch(logs.String()) {
		select {
		case <-deadline:
			t.Fatal("the server doesn't listen")
		default:
		}
	}

	address := "http://" + found[1]
	using := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	key, csr := s.lasting(), s.request()
	old := s.known(oldWorker)
	joined := s.send(using, http.MethodPost, address+"/v1/join",
		joinBody("studio", key, csr, s.statement("join-id", key, csr)), "Bearer "+s.joinToken("join-id"))
	renewed := s.send(using, http.MethodPost, address+"/v1/token",
		map[string]string{"certificateRequest": csr.text}, "Bearer "+s.statement(oldWorker, old, csr))

	for _, got := range []answer{joined, renewed} {
		if got.status >= http.StatusBadRequest || !slices.Equal(got.header["Cache-Control"], []string{"no-store"}) {
			t.Errorf("got %s with Cache-Control %q", got, got.header["Cache-Control"])
		}
	}
}
