// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The worker API of a running server: an ordinary day, and what must never happen.

package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

const (
	invalidToken       = "InvalidToken"
	invalidStatement   = "InvalidStatement"
	invalidCertificate = "InvalidCertificate"
	workerRemoved      = "WorkerRemoved"
	notIssued          = "certificate-not-issued"
	testInstance       = "workload_01kc000000e008000000000009"
)

// The ordinary day: a token, a join, a renewal by each proof, and the end of the
// worker, each with its audit record.
func TestWorkerAPIOrdinaryUse(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	token := server.newToken()

	if token.Address != pastedOrigin || !strings.HasSuffix(token.TrustDomain, ".afakt.internal") {
		t.Errorf("the pasted string has %q and %q", token.Address, token.TrustDomain)
	}

	studio := server.newJoiner(token, "studio")
	// A request that asks for the server's name, and to sign certificates, gets a
	// worker's certificate.
	studio.csr = server.request(studio.key, parseURL(t, spiffe.ServerID(token.domain).String()))
	studio.join()
	checkWorkerCertificate(t, studio, studio.certificate.Leaf)

	held := studio.held()

	got := server.must(held, http.MethodGet, whoamiPath, nil)
	if got.status != http.StatusOK || !strings.Contains(string(got.body), studio.id) {
		t.Errorf("whoami: %s %s", got, got.body)
	}

	body, _ := studio.renewal()

	got = server.must(held, http.MethodPost, renewPath, body)
	if got.status != http.StatusOK || len(server.recordsOf("certificates.issue")) != 0 {
		t.Errorf("renewal with a certificate: %s, records %+v", got, server.records())
	}

	checkRenewalByStatement(t, studio)

	// The network lost the answer to the join, so the worker sends it again.
	first := studio.id

	studio.join()

	if studio.id != first {
		t.Errorf("a second join of %s gave %s", first, studio.id)
	}

	checkJoinRecords(t, studio)
	checkTokensAndRemoval(t, studio)
}

func parseURL(t *testing.T, text string) *url.URL {
	t.Helper()

	parsed, err := url.Parse(text)
	if err != nil {
		t.Fatal(err)
	}

	return parsed
}

// checkWorkerCertificate has nothing but the worker's ID, and signs no certificate.
func checkWorkerCertificate(t *testing.T, member *joiner, leaf *x509.Certificate) {
	t.Helper()

	if len(leaf.URIs) != 1 || leaf.URIs[0].String() != member.workerSubject().String() ||
		leaf.IsCA || leaf.KeyUsage != x509.KeyUsageDigitalSignature || len(leaf.DNSNames) != 0 {
		t.Errorf("a certificate for %v, authority %t, usage %d", leaf.URIs, leaf.IsCA,
			leaf.KeyUsage)
	}
}

func checkRenewalByStatement(t *testing.T, studio *joiner) {
	t.Helper()

	server := studio.server
	body, csr := studio.renewal()
	statement := studio.statement(studio.workerSubject(), csr, time.Now())

	got := server.must(server.client(studio.token.bundle, nil), http.MethodPost, renewPath, body,
		"Bearer "+statement)
	if got.status != http.StatusOK {
		t.Fatalf("renewal with a statement: %s %s", got, got.body)
	}

	serial := studio.certificateOf(got.body).Leaf.SerialNumber.Text(16)

	records := server.recordsOf("certificates.issue")
	if len(records) != 1 || records[0].worker != studio.id || records[0].serial != serial ||
		records[0].address != loopbackV4 || records[0].rule != "" {
		t.Errorf("records of the use of the lasting key: %+v", records)
	}
}

func checkJoinRecords(t *testing.T, studio *joiner) {
	t.Helper()

	der, err := x509.MarshalPKIXPublicKey(&studio.lasting.PublicKey)
	if err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256(der)
	want := record{
		action: "workers.join", actor: "", worker: studio.id, token: studio.token.id,
		name: studio.name, address: loopbackV4, key: hex.EncodeToString(sum[:]),
		serial: "", rule: "", count: 0,
	}

	records := studio.server.recordsOf("workers.join")
	if !slices.Equal(records, []record{want, want}) {
		t.Errorf("records of the two joins: %+v, want twice %+v", records, want)
	}

	created := studio.server.recordsOf("worker-tokens.create")
	if len(created) != 1 || created[0].token != studio.token.id ||
		created[0].actor != ownActor(t) {
		t.Errorf("records of the new token: %+v", created)
	}
}

func checkTokensAndRemoval(t *testing.T, studio *joiner) {
	t.Helper()

	server := studio.server

	listed := server.admin(http.MethodGet, grantsPath)
	if !strings.Contains(string(listed.body), `"usedBy":"`+studio.id+`"`) {
		t.Errorf("the list of tokens: %s", listed.body)
	}

	if got := server.admin(http.MethodDelete, grantsPath+"/"+studio.token.id); got.status !=
		http.StatusConflict {
		t.Errorf("delete a used token: %s", got)
	}

	unused := server.newToken()
	if got := server.admin(http.MethodDelete, grantsPath+"/"+unused.id); got.status !=
		http.StatusNoContent {
		t.Errorf("delete an unused token: %s %s", got, got.body)
	}

	server.remove(studio.id)

	for action, want := range map[string]record{
		"worker-tokens.delete": about("", unused.id),
		"workers.remove":       about(studio.id, ""),
	} {
		records := server.recordsOf(action)
		if len(records) != 1 || records[0].token != want.token ||
			records[0].worker != want.worker ||
			records[0].actor != ownActor(t) {
			t.Errorf("records of %s: %+v", action, records)
		}
	}
}

// ownActor is the actor that a record names for a request of the test's own user.
func ownActor(t *testing.T) string {
	t.Helper()

	name, err := sockets.Self()
	if err != nil {
		t.Fatal(err)
	}

	return name
}

// about is a record with these IDs.
func about(worker, token string) record {
	var wanted record

	wanted.worker, wanted.token = worker, token

	return wanted
}

// remove does what "afakt worker remove" does.
func (s *testServer) remove(workerID string) {
	s.t.Helper()

	seen := s.admin(http.MethodGet, workersPath+"/"+workerID)

	got := s.admin(http.MethodDelete, workersPath+"/"+workerID,
		"If-Match", seen.header.Get("ETag"))
	if got.status != http.StatusOK && got.status != http.StatusNoContent {
		s.t.Fatalf("remove %s: %s %s", workerID, got, got.body)
	}
}

// counting counts the connections that a client opens.
func counting(client *http.Client) (*http.Client, func() int) {
	var (
		mutex sync.Mutex
		dials int
	)

	transport, ok := client.Transport.(*http.Transport)
	if ok {
		dialer := new(net.Dialer)
		transport.DialContext = func(
			ctx context.Context, network, address string,
		) (net.Conn, error) {
			mutex.Lock()
			dials++
			mutex.Unlock()

			return dialer.DialContext(ctx, network, address)
		}
	}

	return client, func() int {
		mutex.Lock()
		defer mutex.Unlock()

		return dials
	}
}

// Never: a right that outlives its end. On one open connection, the next request
// fails.
func TestWorkerAPIRightEnds(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)

	for name, end := range map[string]struct {
		end  func(*joiner)
		want string
	}{
		"the certificate ends": {
			func(*joiner) { server.clock.set(2 * time.Hour) }, "401 " + invalidCertificate,
		},
		"somebody removes the worker": {
			func(member *joiner) { server.remove(member.id) }, "403 " + workerRemoved,
		},
		"the certificate leaves the list": {
			func(member *joiner) {
				err := server.issuer.ForgetWorkerCertificates(t.Context(), member.id)
				if err != nil {
					t.Fatal(err)
				}
			}, "401 " + invalidCertificate,
		},
	} {
		server.clock.set(0)

		member := server.joined("worker-" + strconv.Itoa(len(name)))
		held, dials := counting(member.held())
		body, _ := member.renewal()

		before := server.must(held, http.MethodGet, whoamiPath, nil)
		if before.status != http.StatusOK {
			t.Fatalf("%s: before: %s %s", name, before, before.body)
		}

		end.end(member)

		for route, got := range map[string]answer{
			"whoami":  server.must(held, http.MethodGet, whoamiPath, nil),
			"renewal": server.must(held, http.MethodPost, renewPath, body),
		} {
			if cell(got) != end.want {
				t.Errorf("%s, %s: got %q, want %q", name, route, cell(got), end.want)
			}
		}

		if dials() != 1 {
			t.Errorf("%s: %d connections, and not one that stayed open", name, dials())
		}
	}
}

// A removed worker's lasting key gets no certificate, and only its owner learns why.
func TestWorkerAPIRemovedWorker(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	gone := server.joined("gone")
	server.remove(gone.id)

	bare := server.client(gone.token.bundle, nil)
	body, csr := gone.renewal()

	got := server.must(bare, http.MethodPost, renewPath, body,
		"Bearer "+gone.statement(gone.workerSubject(), csr, time.Now()))
	if !got.is(http.StatusForbidden, workerRemoved) {
		t.Errorf("the removed worker's key: %s", got)
	}

	stranger := server.newJoiner(gone.token, "stranger")
	stranger.id = "worker_01kc000000e00800000000000f"
	wrong := *stranger
	wrong.id = gone.id

	unknown := server.must(server.client(gone.token.bundle, nil), http.MethodPost, renewPath,
		body, "Bearer "+stranger.statement(stranger.workerSubject(), csr, time.Now()))
	removed := server.must(server.client(gone.token.bundle, nil), http.MethodPost, renewPath,
		body, "Bearer "+wrong.statement(wrong.workerSubject(), csr, time.Now()))

	if cell(unknown) != refusedStatement || cell(removed) != cell(unknown) {
		t.Errorf("a wrong signature: %q for an unknown worker, %q for a removed one",
			cell(unknown), cell(removed))
	}

	again, err := gone.sendJoin(server.client(gone.token.bundle, nil))
	if err != nil || !again.is(http.StatusForbidden, workerRemoved) {
		t.Errorf("join again with the old token: %s, %v", again, err)
	}
}

// Never: an expired proof that still works.
func TestWorkerAPIExpiredProofs(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)

	// A token of ten minutes ago, which ended five minutes ago.
	server.clock.set(-10 * time.Minute)
	token := server.newToken()
	server.clock.set(0)

	got, err := server.newJoiner(token, "late").sendJoin(server.client(token.bundle, nil))
	if err != nil || !got.is(http.StatusUnauthorized, invalidToken) {
		t.Errorf("an expired worker token: %s %v", got, err)
	}

	member := server.joined("studio")
	body, csr := member.renewal()

	got = server.must(server.client(member.token.bundle, nil), http.MethodPost, renewPath, body,
		"Bearer "+member.statement(member.workerSubject(), csr, time.Now().Add(-20*time.Minute)))
	if !got.is(http.StatusUnauthorized, invalidStatement) {
		t.Errorf("an expired statement: %s", got)
	}

	if issued := server.recordsOf("certificates.issue"); len(issued) != 1 ||
		issued[0].rule != "expiry" {
		t.Errorf("the refusal's record: %+v", issued)
	}
}

// forge signs a worker's certificate with a copy of the authority's key.
func forge(t *testing.T, member *joiner, serial *big.Int, key *ecdsa.PrivateKey) *tls.Certificate {
	t.Helper()

	kept, err := member.server.keys.ReadServerKey(t.Context(), "authority")
	if err != nil {
		t.Fatal(err)
	}

	block, _ := pem.Decode(kept.Reveal())
	if block == nil {
		t.Fatal("the authority's key isn't PEM")
	}

	authorityKey, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}

	member.server.secrets = append(
		member.server.secrets,
		strings.Split(string(kept.Reveal()), "\n")[1],
	)

	template := new(x509.Certificate)
	template.SerialNumber = serial
	template.URIs = []*url.URL{parseURL(t, member.workerSubject().String())}
	template.NotBefore, template.NotAfter = time.Now().Add(-time.Minute), time.Now().Add(time.Hour)
	template.KeyUsage = x509.KeyUsageDigitalSignature
	template.ExtKeyUsage = []x509.ExtKeyUsage{
		x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth,
	}

	der, err := x509.CreateCertificate(rand.Reader, template,
		member.token.bundle.Authorities()[0], &key.PublicKey, authorityKey)
	if err != nil {
		t.Fatal(err)
	}

	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	return presented(der, key, leaf)
}

// refusedEverywhere tries a certificate on each route of the worker API.
func refusedEverywhere(
	t *testing.T, member *joiner, name string, forged *http.Client,
	body worker.RenewalRequest,
) {
	t.Helper()

	server := member.server

	for route, got := range map[string]answer{
		"whoami":  server.must(forged, http.MethodGet, whoamiPath, nil),
		"renewal": server.must(forged, http.MethodPost, renewPath, body),
	} {
		if !got.is(http.StatusUnauthorized, invalidCertificate) {
			t.Errorf("%s, %s: got %s", name, route, got)
		}
	}

	join, err := server.newJoiner(server.newToken(), "forger").sendJoin(forged)
	if err != nil || !join.is(http.StatusUnauthorized, invalidCertificate) {
		t.Errorf("%s, join: got %s, %v", name, join, err)
	}
}

// checkFirstRefusal expects one record: repeated refusals of one rule from one address
// count together.
func checkFirstRefusal(t *testing.T, member *joiner, serials []string) {
	t.Helper()

	records := member.server.recordsOf("certificates.check")
	if len(records) != 1 || records[0].rule != notIssued || records[0].worker != member.id ||
		!slices.Contains(serials, records[0].serial) || records[0].address != loopbackV4 {
		t.Errorf("records: %+v", records)
	}
}

// Never: a certificate that the server didn't issue.
func TestWorkerAPICertificateNotIssued(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	member := server.joined("studio")
	listed := member.certificate.Leaf.SerialNumber
	body, _ := member.renewal()

	serials := make([]string, 0, 2)

	for name, serial := range map[string]*big.Int{
		"a serial number of its own": big.NewInt(424242), "a listed serial number": listed,
	} {
		refusedEverywhere(t, member, name, server.client(member.token.bundle,
			forge(t, member, serial, newKey(t))), body)
		serials = append(serials, serial.Text(16))
	}

	checkFirstRefusal(t, member, serials)

	server.clock.set(2 * time.Minute)

	got := server.must(server.client(member.token.bundle, forge(t, member, listed, newKey(t))),
		http.MethodGet, whoamiPath, nil)

	records := server.recordsOf("certificates.check")
	if !got.is(http.StatusUnauthorized, invalidCertificate) || len(records) != 2 ||
		records[1].count != 6 {
		t.Errorf("after a while: %s, records %+v", got, records)
	}

	if log := server.log.String(); !strings.Contains(log, `"level":"WARN"`) ||
		!strings.Contains(log, "didn't issue") {
		t.Errorf("no warning: %s", log)
	}

	server.clock.set(0)

	if got := server.must(
		member.held(),
		http.MethodGet,
		whoamiPath,
		nil,
	); got.status != http.StatusOK {
		t.Errorf("the listed certificate: %s", got)
	}
}

// Never: a join without a record.
func TestWorkerAPIJoinWithoutRecord(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	member := server.newJoiner(server.newToken(), "studio")

	server.execute("audit", `CREATE TRIGGER no_join_record BEFORE INSERT ON audit_events
		WHEN NEW.action = 'workers.join' BEGIN SELECT RAISE(ABORT, 'no room'); END`)

	got, err := member.sendJoin(server.client(member.token.bundle, nil))
	if err != nil || got.status != http.StatusInternalServerError {
		t.Fatalf("a join without its record: %s %s %v", got, got.body, err)
	}

	listed := server.admin(http.MethodGet, workersPath)
	if strings.Contains(string(listed.body), "studio") {
		t.Errorf("a worker without a record: %s", listed.body)
	}

	server.execute("audit", "DROP TRIGGER no_join_record")
	member.join() // The token still works.
}

// Never: two workers from one token.
func TestWorkerAPIOneTokenManyJoins(t *testing.T) {
	t.Parallel()

	const joins = 100

	server := startWorkerAPI(t)
	token := server.newToken()
	client := server.client(token.bundle, nil)

	type prepared struct {
		body   worker.JoinRequest
		header string
	}

	requests := make([]prepared, joins)
	for i := range requests {
		member := server.newJoiner(token, "worker-"+strconv.Itoa(i))
		requests[i] = prepared{member.joinBody(member.joinStatement()), "Bearer " + token.JoinToken}
	}

	// The first answer opens the connection that the others share.
	server.must(client, http.MethodGet, whoamiPath, nil)

	var (
		group    sync.WaitGroup
		mutex    sync.Mutex
		statuses = map[string]int{}
	)

	for _, request := range requests {
		group.Go(func() {
			got := server.concurrent(client, request.body, request.header)

			mutex.Lock()
			defer mutex.Unlock()

			statuses[got]++
		})
	}

	group.Wait()

	if statuses[createdCell] != 1 || statuses["401 WorkerTokenUsed"] != joins-1 {
		t.Errorf("answers: %v", statuses)
	}

	if workers := server.count("workloads", "SELECT count(*) FROM workers"); workers != 1 {
		t.Errorf("%d workers", workers)
	}
}

// Never: a server that breaks without the worker API. Without an origin and without
// a key file, it serves as before, and has no authority.
func TestWorkerAPIWithoutOrigin(t *testing.T) {
	t.Parallel()

	server := newTestServer(t)
	server.start()

	if got := server.admin(http.MethodGet, "/api/v1/system/status"); got.status != http.StatusOK {
		t.Errorf("status: %s", got)
	}

	if got := server.admin(http.MethodGet, grantsPath); got.status != http.StatusOK {
		t.Errorf("list tokens: %s %s", got, got.body)
	}

	created := server.admin(http.MethodPost, grantsPath)
	if !created.is(http.StatusConflict, "WorkerAPIOriginNotSet") ||
		!strings.Contains(string(created.body), "server.worker_api_origin") {
		t.Errorf("create a token: %s %s", created, created.body)
	}

	gone := server.admin(http.MethodDelete, grantsPath+"/worker_token_01kc000000e008000000000001")
	if gone.status != http.StatusNotFound {
		t.Errorf("delete a token: %s %s", gone, gone.body)
	}

	if made := server.count("identity", "SELECT count(*) FROM identity_authorities"); made != 0 {
		t.Errorf("%d authorities", made)
	}

	if log := server.log.String(); strings.Contains(log, workerAPIListener) ||
		strings.Contains(log, workloadAPIListener) {
		t.Errorf("the log has a worker API or a workload API: %s", log)
	}
}

// An authority or a listener that can't start stops the start of the server.
func TestWorkerAPICannotStart(t *testing.T) {
	t.Parallel()

	busy, err := new(net.ListenConfig).Listen(t.Context(), "tcp", net.JoinHostPort(loopbackV4, "0"))
	if err != nil || busy == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = busy.Close() })

	first := startWorkerAPI(t)
	first.stop()

	other := newTestServer(t)
	other.key = filepath.Join(filepath.Dir(other.key), "other")
	writeKey(t, other.key, "x")

	for name, test := range map[string]struct {
		args []string
		want []string
	}{
		"a port in use": {
			append(first.workerAPIArgs(),
				"--worker-api-port="+strconv.Itoa(portOf(t, busy.Addr()))),
			[]string{busy.Addr().String(), "server.worker_api_port"},
		},
		"another key": {
			append(first.workerAPIArgs(), "--secrets-key-file="+other.key),
			[]string{"server.worker_api_origin", "the key file that the server had before"},
		},
		"another key, for af alone": {
			[]string{"--secrets-key-file=" + other.key, afOriginFlag},
			[]string{"for af (server.af_api_origin)", "unset server.af_api_origin to start"},
		},
		"another key, for both": {
			append(first.workerAPIArgs(), "--secrets-key-file="+other.key, afOriginFlag),
			[]string{"server.af_api_origin to start without the authority"},
		},
		"another trust domain": {
			append(first.workerAPIArgs(), "--trust-domain=other.example.com"),
			[]string{"server.trust_domain", "server.worker_api_origin"},
		},
	} {
		first.launch(test.args...)

		code := first.exit()
		log := first.log.String()

		for _, want := range test.want {
			if code == 0 || !strings.Contains(log, want) {
				t.Errorf("%s: status %d without %q: %s", name, code, want, log)
			}
		}
	}
}

func portOf(t *testing.T, address net.Addr) int {
	t.Helper()

	tcp, ok := address.(*net.TCPAddr)
	if !ok {
		t.Fatal(address)
	}

	return tcp.Port
}

// Never: a secret in a record, a log or an answer.
func TestWorkerAPINoSecretInARecord(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	member := server.joined("studio")
	bare := server.client(member.token.bundle, nil)
	body, csr := member.renewal()
	good := member.statement(member.workerSubject(), csr, time.Now())

	server.must(bare, http.MethodPost, renewPath, body, "Bearer "+good)
	server.must(member.held(), http.MethodPost, renewPath, body)

	// A failure of each.
	server.must(member.held(), http.MethodPost, renewPath, body, "Bearer "+good)
	server.must(bare, http.MethodPost, renewPath, body, "Bearer "+good+"x")
	server.must(bare, http.MethodPost, renewPath, body, "Bearer "+member.token.JoinToken)

	_, another := member.renewal()
	server.must(bare, http.MethodPost, renewPath,
		worker.RenewalRequest{CertificateRequest: another}, "Bearer "+good)
	server.must(bare, http.MethodPost, renewPath,
		map[string]string{csrKey: csr, "more": good}, "Bearer "+good)

	stranger := server.newJoiner(member.token, "stranger")

	got, err := stranger.sendJoin(bare)
	if err != nil || !got.is(http.StatusUnauthorized, "WorkerTokenUsed") {
		t.Errorf("a used token: %s %v", got, err)
	}

	bad := stranger.joinBody(stranger.joinStatement())
	bad.CertificateRequest = strings.ReplaceAll(csr, "REQUEST", "REQUESTS")
	server.must(bare, http.MethodPost, joinPath, bad, "Bearer "+member.token.JoinToken)
	server.must(bare, http.MethodPost, joinPath, stranger.joinBody(good),
		"Bearer "+member.token.JoinToken+"x")

	if refused := server.recordsOf("workers.join"); len(refused) < 3 {
		t.Errorf("records of the refused joins: %+v", refused)
	}

	checkNoSecrets(t, server)
}

func checkNoSecrets(t *testing.T, server *testServer) {
	t.Helper()

	var records strings.Builder

	for _, one := range server.records() {
		records.WriteString(strings.Join([]string{
			one.action, one.actor, one.worker, one.token, one.name, one.address, one.key,
			one.serial, one.rule,
		}, " ") + "\n")
	}

	for place, text := range map[string]string{
		"the log": server.log.String(), "an audit record": records.String(),
		"an answer": strings.Join(server.answers, "\n"),
	} {
		if strings.Contains(text, "PRIVATE KEY") {
			t.Errorf("%s has a private key", place)
		}

		for _, secret := range server.secrets {
			if strings.Contains(text, secret) {
				t.Errorf("%s has %q", place, secret)
			}
		}
	}
}
