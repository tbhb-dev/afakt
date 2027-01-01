// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The workload API of a running server: an ordinary day, and what must never happen.

package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/sdk/go/worker"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

// The ordinary day: a worker gets the first token of a claimed instance, and the
// supervisor renews it, and gets its certificate and the tokens of its proxy.
func TestWorkloadAPIOrdinaryUse(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	member := server.newHolder("studio")
	mine := member.claims("claude-code:primary")

	given := reissuedWithSDK(t, mine)
	first := string(given.Token)
	checkFirstToken(t, server, mine, given)

	client, err := workload.NewClientWithResponses(
		server.workloads, workload.WithHTTPClient(server.supervisor(member.token.bundle)),
	)
	if err != nil || client == nil {
		t.Fatal(err)

		return
	}

	csr := server.request(newKey(t))

	got, err := client.IssueWorkloadTokensWithResponse(t.Context(), workload.TokenRequest{
		Audiences: &[]workload.Audience{
			workload.AudienceWorkloadApi, workload.AudienceLlm,
		},
		CertificateRequest: new(workload.CertificateRequest(csr)),
	}, bearerHeader(first))
	if err != nil || got == nil || got.JSON200 == nil || len(got.JSON200.Tokens) != 2 ||
		got.JSON200.Certificate == nil {
		t.Fatalf("renewal: %v %+v", err, got)

		return
	}

	server.keep(got.Body)
	checkRenewedTokens(t, server, mine, first, *got.JSON200)
	checkCertificateAlone(t, mine, string(got.JSON200.Tokens[0].Token), csr)
	checkOneWayEach(t, server, mine, first)
}

// The new token works, also for a certificate alone, and with no tokens then.
func checkCertificateAlone(t *testing.T, mine claimed, token, csr string) {
	t.Helper()

	server := mine.holder.server

	answered, err := server.call(server.supervisor(mine.holder.token.bundle), http.MethodPost,
		tokenPath, certificateRequest(csr), "Bearer "+token)
	if err != nil {
		t.Fatal(err)
	}

	alone := issued(t, answered)
	if len(alone.Tokens) != 0 || alone.Certificate == nil ||
		!strings.Contains(string(answered.body), `"tokens":[]`) ||
		answered.header.Get("Cache-Control") != noStore {
		t.Errorf("a certificate alone: %s", answered.body)
	}
}

func bearerHeader(token string) workload.RequestEditorFn {
	return func(_ context.Context, request *http.Request) error {
		request.Header.Set("Authorization", "Bearer "+token)

		return nil
	}
}

// reissuedWithSDK is the first token, as the worker's client gets it.
func reissuedWithSDK(t *testing.T, mine claimed) worker.ReissueAnswer {
	t.Helper()

	server := mine.holder.server

	var none worker.ReissueAnswer

	client, err := worker.NewClientWithResponses(
		server.address, worker.WithHTTPClient(mine.holder.held()),
	)
	if err != nil || client == nil {
		t.Fatal(err)

		return none
	}

	got, err := client.ReissueWorkloadInstanceTokenWithResponse(
		t.Context(), mine.instance, worker.ReissueRequest{Run: 1},
	)
	if err != nil || got == nil || got.JSON200 == nil ||
		got.HTTPResponse.Header.Get("Cache-Control") != noStore {
		t.Fatalf("reissue: %v %+v", err, got)

		return none
	}

	server.keep(got.Body)

	return *got.JSON200
}

// checkFirstToken is for the workload API, names the instance, and has its record.
func checkFirstToken(
	t *testing.T, server *testServer, mine claimed, given worker.ReissueAnswer,
) {
	t.Helper()

	domain := mine.holder.token.domain
	claims := claimsOf(t, string(given.Token))
	subject := "spiffe://" + domain.String() + "/workload/" + mine.workload
	audience := "spiffe://" + domain.String() + "/service/workload-api"

	if claims["sub"] != subject || !oneAudience(claims, audience) ||
		claims[instanceClaim] != 1.0 || claims[vouchedClaim] == nil ||
		given.ExpiresInSeconds != 86400 || given.WorkloadAPIOrigin != supervisorOrigin {
		t.Errorf("the first token: %v, %d s, %s", claims, given.ExpiresInSeconds,
			given.WorkloadAPIOrigin)
	}

	raw, err := given.TrustBundle.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}

	_, err = spiffe.ParseBundle(domain, raw)
	if err != nil {
		t.Errorf("the trust bundle: %v", err)
	}

	jti, _ := claims["jti"].(string)
	want := [][4]string{{mine.holder.id, mine.instance, jti, loopbackV4}}

	if records := server.reissueRecords(); !slices.Equal(records, want) {
		t.Errorf("records: %v, want %v", records, want)
	}
}

func oneAudience(claims map[string]any, want string) bool {
	audiences, ok := claims["aud"].([]any)

	return ok && len(audiences) == 1 && audiences[0] == want
}

func checkRenewedTokens(
	t *testing.T, server *testServer, mine claimed, first string,
	given workload.TokenAnswer,
) {
	t.Helper()

	old := claimsOf(t, first)

	checkRenewed(t, mine, old, given.Tokens[0], renewed{"workload-api", 86400, old[vouchedClaim]})
	checkRenewed(t, mine, old, given.Tokens[1], renewed{"llm", 300, nil})

	leaf := leafOf(t, *given.Certificate)
	if len(leaf.URIs) != 1 || leaf.URIs[0].String() != old["sub"] {
		t.Errorf("a certificate for %v", leaf.URIs)
	}

	// Only the reissue has a record, and no renewal.
	if records := server.reissueRecords(); len(records) != 1 {
		t.Errorf("records: %v", records)
	}
}

// renewed is what one token of a renewal has to be.
type renewed struct {
	audience string
	seconds  int
	vouched  any // Only the token for the workload API has a time.
}

func checkRenewed(
	t *testing.T, mine claimed, old map[string]any, token workload.IssuedToken, want renewed,
) {
	t.Helper()

	claims := claimsOf(t, string(token.Token))
	audience := "spiffe://" + mine.holder.token.domain.String() + "/service/" + want.audience

	if string(token.Audience) != want.audience || token.ExpiresInSeconds != want.seconds ||
		!oneAudience(claims, audience) || claims["sub"] != old["sub"] {
		t.Errorf("%s: %d s, %v", want.audience, token.ExpiresInSeconds, claims)
	}

	if claims[instanceClaim] != 1.0 || claims[vouchedClaim] != want.vouched ||
		claims["jti"] == old["jti"] {
		t.Errorf("%s: %v", want.audience, claims)
	}
}

func leafOf(t *testing.T, text string) *x509.Certificate {
	t.Helper()

	block, rest := pem.Decode([]byte(text))
	if block == nil || len(rest) != 0 {
		t.Fatalf("no certificate in %q", text)

		return new(x509.Certificate)
	}

	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil || leaf == nil {
		t.Fatal(err)

		return new(x509.Certificate)
	}

	return leaf
}

// The routes for credentials and for the workspace are on the workload API. The one for
// credentials stays on link.sock, too, and the one for the workspace doesn't.
func checkOneWayEach(t *testing.T, server *testServer, mine claimed, token string) {
	t.Helper()

	client := server.supervisor(mine.holder.token.bundle)

	for _, route := range []string{
		"GET " + tokenPath,
		"POST " + instancePath(mine.instance, "reissue"),
		"POST /v1/llm/requests",
		"POST " + joinPath,
		"GET " + whoamiPath,
		"POST /v1/worker-reports",
		"GET " + grantsPath,
		"GET /healthz",
	} {
		method, path, _ := strings.Cut(route, " ")

		for _, authorization := range [][]string{{"Bearer " + token}, nil} {
			got, err := server.call(client, method, path, map[string]string{}, authorization...)
			if err != nil || got.status != http.StatusNotFound {
				t.Errorf("%s on the workload API: %s, %v", route, got, err)
			}
		}
	}

	link := unixClient(server.dir + "/" + linkSocketFile)

	status, body := doRequest(t, link, http.MethodPost, "http://unix"+tokenPath)
	if status != http.StatusNotFound {
		t.Errorf("%s on link.sock: %d %s", tokenPath, status, body)
	}

	checkClaimRoutes(t, link, mine)
}

// The local socket still serves the route for a claimed instance's credentials, and no
// longer the one for its workspace.
func checkClaimRoutes(t *testing.T, link *http.Client, mine claimed) {
	t.Helper()

	run, reservation := strconv.Itoa(mine.holder.run), strconv.Itoa(mine.reservation)

	status, body := doRequest(t, link, http.MethodGet, "http://unix"+
		instancePath(mine.instance, "credentials")+"?id="+mine.holder.id+
		"&run="+run+"&reservation="+reservation)
	if status != http.StatusOK {
		t.Errorf("the credentials on link.sock: %d %s", status, body)
	}

	status, body = doRequest(t, link, http.MethodPost,
		"http://unix"+instancePath(mine.instance, "workspace"))
	if status != http.StatusNotFound {
		t.Errorf("the workspace on link.sock: %d %s", status, body)
	}
}

// Never: a token for somebody else's instance.
func TestWorkloadAPIReissueOnlyOwn(t *testing.T) {
	t.Parallel()

	server := startQuickWorkerAPI(t)
	member := server.newHolder("studio")
	mine := member.claims("")
	other := server.newHolder("other")
	gone := server.newHolder("gone")
	missing := "workload_instance_01kc000000e00800000000000f"

	refused := func(name string, got answer, want string) {
		t.Helper()

		if cell(got) != want || strings.Contains(string(got.body), "eyJ") {
			t.Errorf("%s: got %s %s, want %s", name, got, got.body, want)
		}
	}

	of := other.reissue(mine.instance, 1)
	refused("another worker", of, "404 NotFound")

	none := other.reissue(missing, 1)
	if !sameButForTheTrace(of, none) {
		t.Errorf("another worker's instance and a missing one:\n%s\n%s", of.body, none.body)
	}

	refused("no instance", member.reissue(missing, 1), "404 NotFound")

	server.remove(gone.id)
	refused("a removed worker", gone.reissue(mine.instance, 1), "403 WorkerRemoved")

	// A newer run of the worker has reported.
	member.run, member.sequence = 3, 0
	member.report()
	refused("an older run", member.reissue(mine.instance, 2), "409 RunSuperseded")

	if got := member.reissue(mine.instance, 3); got.status != http.StatusOK {
		t.Errorf("the latest run: %s %s", got, got.body)
	}

	mine.end()
	refused("an ended instance", member.reissue(mine.instance, 3), "403 InstanceEnded")

	// Only the worker that had claimed it learns that it has ended.
	if ended := other.reissue(mine.instance, 1); !sameButForTheTrace(ended, none) {
		t.Errorf("an ended instance of another worker: %s %s", ended, ended.body)
	}

	if records := server.reissueRecords(); len(records) != 1 {
		t.Errorf("a refusal has a record of a token: %v", records)
	}
}

// Never: a record of a workspace for another instance, or for one that has a stop or
// has ended. The instance's own token records it.
func TestWorkloadAPIWorkspaceOnlyOwn(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	mine := server.newHolder("studio").claims("")
	stopped := server.newHolder("other").claims("")
	ended := server.newHolder("gone").claims("")
	client := server.supervisor(mine.holder.token.bundle)
	own, halted, gone := mine.token(), stopped.token(), ended.token()
	commit := strings.Repeat("a", 40)

	server.execute("workloads", `UPDATE workload_instances
		SET stop_requested_at=claimed_at, stop_reason='user-request'
		WHERE id='`+stopped.instance+`'`)
	ended.end()

	for _, row := range []struct{ instance, token, want string }{
		{stopped.instance, own, "404 NotFound"},
		{stopped.instance, halted, "409 WorkspaceNotAccepted"},
		{ended.instance, gone, notCurrent},
		{mine.instance, own, "204 "},
	} {
		got, err := server.call(client, http.MethodPost, instancePath(row.instance, "workspace"),
			map[string]string{"commit": commit, "branch": "main"}, "Bearer "+row.token)
		if err != nil || cell(got) != row.want {
			t.Errorf("%s: got %q and %v, want %q", row.instance, cell(got), err, row.want)
		}
	}

	all := "SELECT count(*) FROM workloads WHERE workspace_commit IS NOT NULL"
	kept := all + " AND id='" + mine.workload + "' AND workspace_commit='" + commit +
		"' AND workspace_branch='main'"

	if server.count("workloads", all) != 1 || server.count("workloads", kept) != 1 {
		t.Error("the server didn't keep the one record of the instance's own workspace")
	}
}

// Never: a right that outlives its instance. On one open connection, the next request
// fails.
func TestWorkloadAPIRightEnds(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(*testing.T, claimed){
		"the instance has ended":       func(_ *testing.T, mine claimed) { mine.end() },
		"a newer instance has started": startNewer,
		"somebody removes the worker": func(t *testing.T, mine claimed) {
			t.Helper()
			mine.forceRemoval()
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := startWorkerAPI(t)
			mine := server.newHolder("studio").claims("")
			held, dials := counting(server.supervisor(mine.holder.token.bundle))
			token := mine.token()

			renewed := newToken(t, server.renew(held, token, forWorkload))

			end(t, mine)

			for which, token := range map[string]string{"first": token, "renewed": renewed} {
				got := server.renew(held, token, forWorkload)
				if cell(got) != notCurrent {
					t.Errorf("the %s token: got %q, want %q", which, cell(got), notCurrent)
				}

				got = server.credentials(held, mine.instance, "Bearer "+token)
				if cell(got) != notCurrent {
					t.Errorf("credentials with the %s token: got %q, want %q",
						which, cell(got), notCurrent)
				}
			}

			if dials() != 1 {
				t.Errorf("%d connections, and not one that stayed open", dials())
			}
		})
	}
}

// forceRemoval does what "afakt worker remove --force" does.
func (c claimed) forceRemoval() {
	server := c.holder.server
	server.t.Helper()

	seen := server.admin(http.MethodGet, workersPath+"/"+c.holder.id)

	got := server.admin(http.MethodDelete, workersPath+"/"+c.holder.id+"?force=true",
		"If-Match", seen.header.Get("ETag"))
	if got.status != http.StatusOK {
		server.t.Fatalf("remove: %s %s", got, got.body)
	}
}

// startNewer gives the workload a second instance that the same worker has claimed. A
// one-off workload gets none from the server, so this writes its row. The first
// instance is open again after that, although no rule of the server does such a thing:
// its number alone has to refuse its tokens.
func startNewer(t *testing.T, mine claimed) {
	t.Helper()

	server := mine.holder.server
	newer := "workload_instance_01kc000000e008000000000002"

	mine.end()
	server.execute("workloads", `INSERT INTO workload_instances
		(id, workload_id, project_id, request_namespace, request_key, request_digest, queued_at,
		command, is_exclusive, state, ended_at, outcome, exit_code, worker_id, reservation_no,
		reserved_at, claimed_at, revision, number)
		SELECT '`+newer+`', workload_id, project_id, 'internal', 'newer', request_digest,
		queued_at, command, 0, 'ended', ended_at, outcome, exit_code, worker_id, reservation_no + 1,
		reserved_at, claimed_at, 1, 2 FROM workload_instances WHERE id='`+mine.instance+`'`)
	server.execute("workloads", `UPDATE workload_instances
		SET state='claimed', ended_at=NULL, outcome=NULL, exit_code=NULL
		WHERE id='`+mine.instance+`'`)

	if count := server.count("workloads",
		"SELECT count(*) FROM workload_instances WHERE number=2"); count != 1 {
		t.Fatalf("%d newer instances", count)
	}
}

// Never: a renewal without an end. A supervisor that renews every seven minutes gets
// its last token before 24 hours are over, until its worker vouches again.
func TestWorkloadAPIRenewalEnds(t *testing.T) {
	t.Parallel()

	const every = 7 * time.Minute

	server := startWorkerAPI(t)
	mine := server.newHolder("studio").claims("claude-code:primary")
	client := server.supervisor(mine.holder.token.bundle)
	token := mine.token()
	vouched := claimsOf(t, token)[vouchedClaim]
	renewals := 0

	for ; renewals < 1000; renewals++ {
		server.vouched.set(time.Duration(renewals+1) * every)

		got := server.renew(client, token, forWorkload)
		if got.status != http.StatusOK {
			if cell(got) != tooOld {
				t.Fatalf("after %d renewals: %s %s", renewals, got, got.body)
			}

			break
		}

		token = newToken(t, got)
		if now := claimsOf(t, token)[vouchedClaim]; now != vouched {
			t.Fatalf(
				"renewal %d moved the time of the vouching: %v to %v",
				renewals+1,
				vouched,
				now,
			)
		}
	}

	// 205 times 7 minutes is 23:55, and the next is 24:02.
	if renewals != 205 {
		t.Errorf("%d renewals, want 205", renewals)
	}

	// Nothing else comes with the refused token either.
	for _, body := range []map[string]any{
		asking(forModels), certificateRequest(server.request(newKey(t))),
	} {
		got, err := server.call(client, http.MethodPost, tokenPath, body, "Bearer "+token)
		if err != nil || cell(got) != tooOld {
			t.Errorf("after 24 hours, %v: %s, %v", body, got, err)
		}
	}

	again := mine.token()
	if got := server.renew(client, again, forWorkload); got.status != http.StatusOK {
		t.Errorf("after a reissue: %s %s", got, got.body)
	}

	checkWithoutTheClaim(t, server, client, again)
}

// A token without the time of a vouching counts as too old.
func checkWithoutTheClaim(t *testing.T, server *testServer, client *http.Client, like string) {
	t.Helper()

	claims := claimsOf(t, like)
	delete(claims, vouchedClaim)

	got := server.renew(client, server.signed(like, claims), forWorkload)
	if cell(got) != tooOld {
		t.Errorf("a token without the claim: %s %s", got, got.body)
	}
}

// Never: a name from the request. A certificate request that names others gives a
// certificate with the token's workload, and nothing else of the request.
func TestWorkloadAPICertificateNames(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	member := server.newHolder("studio")
	mine := member.claims("")
	other := server.create("") // A workload of somebody else.
	client := server.supervisor(member.token.bundle)
	token := mine.token()
	domain := member.token.domain.String()
	key := newKey(t)

	got, err := server.call(client, http.MethodPost, tokenPath,
		certificateRequest(askingFor(t, key,
			"spiffe://"+domain+"/workload/"+other.Id,
			"spiffe://"+domain+"/server",
			"spiffe://"+domain+"/worker/"+member.id,
		)), "Bearer "+token)
	if err != nil {
		t.Fatal(err)
	}

	given := issued(t, got)
	if given.Certificate == nil {
		t.Fatalf("no certificate: %s", got.body)

		return
	}

	leaf := leafOf(t, *given.Certificate)
	checkWorkloadCertificate(t, leaf,
		parseURL(t, "spiffe://"+domain+"/workload/"+mine.workload))

	if !key.PublicKey.Equal(leaf.PublicKey) {
		t.Error("the certificate has another key than the request's")
	}

	checkRefusedRequests(t, server, client, token, server.request(key))
}

// askingFor makes a certificate request that asks for these names, for others of
// each other kind, and for an authority's rights.
func askingFor(t *testing.T, key *ecdsa.PrivateKey, names ...string) string {
	t.Helper()

	template := new(x509.CertificateRequest)
	template.Subject.CommonName, template.Subject.Organization = "server", []string{"other"}
	template.DNSNames = []string{"workload-api.example.test"}
	template.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1)}
	template.EmailAddresses = []string{"root@example.test"}

	for _, name := range names {
		template.URIs = append(template.URIs, parseURL(t, name))
	}

	// The extension basicConstraints with CA true.
	template.ExtraExtensions = []pkix.Extension{{
		Id: asn1.ObjectIdentifier{2, 5, 29, 19}, Critical: true,
		Value: []byte{0x30, 0x03, 0x01, 0x01, 0xff},
	}}

	der, err := x509.CreateCertificateRequest(rand.Reader, template, key)
	if err != nil {
		t.Fatal(err)
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: csrBlockType, Headers: nil, Bytes: der}))
}

// A request that the server refuses gives nothing, not even the tokens beside it.
func checkRefusedRequests(
	t *testing.T, server *testServer, client *http.Client, token, good string,
) {
	t.Helper()

	for name, request := range map[string]string{
		"none": "", "no PEM": "request", "a changed one": changed(t, good),
	} {
		body := asking(forWorkload)
		body[csrKey] = request

		got, err := server.call(client, http.MethodPost, tokenPath, body, "Bearer "+token)
		if err != nil || cell(got) != badRequest || strings.Contains(string(got.body), "eyJ") {
			t.Errorf("%s: %s %s %v", name, got, got.body, err)
		}
	}
}

// changed is a certificate request whose signature doesn't fit anymore.
func changed(t *testing.T, request string) string {
	t.Helper()

	block, _ := pem.Decode([]byte(request))
	if block == nil {
		t.Fatal("no certificate request")

		return ""
	}

	// The last byte is one of the signature.
	block.Bytes[len(block.Bytes)-1] ^= 1

	return string(pem.EncodeToMemory(block))
}

// checkWorkloadCertificate has nothing but the workload's ID, and signs no certificate.
func checkWorkloadCertificate(t *testing.T, leaf *x509.Certificate, want *url.URL) {
	t.Helper()

	if len(leaf.URIs) != 1 || leaf.URIs[0].String() != want.String() || leaf.IsCA ||
		leaf.KeyUsage != x509.KeyUsageDigitalSignature || len(leaf.DNSNames) != 0 ||
		len(leaf.IPAddresses) != 0 || len(leaf.EmailAddresses) != 0 ||
		len(leaf.Subject.Names) != 0 {
		t.Errorf("a certificate for %v %v %v %q, authority %t, usage %d", leaf.URIs,
			leaf.DNSNames, leaf.IPAddresses, leaf.Subject, leaf.IsCA, leaf.KeyUsage)
	}
}

// Never: more rights than the spec has. One refused audience refuses the whole request.
func TestWorkloadAPIRights(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	member := server.newHolder("studio")
	client := server.supervisor(member.token.bundle)
	without := member.claims("").token()
	with := server.newHolder("modelled").claims("claude-code:primary").token()

	if got := server.renew(client, with, forModels); got.status != http.StatusOK {
		t.Errorf("with a model account: %s %s", got, got.body)
	}

	for name, test := range map[string]struct {
		token, want, names string
		body               map[string]any
	}{
		"models without an account": {without, notAllowed, forModels, asking(forModels)},
		"one of two":                {without, notAllowed, forModels, asking(forWorkload, forModels)},
		"the API without an entry":  {without, notAllowed, "for api", asking(forAPI)},
		"the API beside an account": {with, notAllowed, "for api", asking(forModels, forAPI)},
		"signatures":                {with, badRequest, "", asking("signing")},
		"the worker API":            {with, badRequest, "", asking("worker-api")},
		"an audience twice":         {with, badRequest, "", asking(forModels, forModels)},
		"nothing":                   {with, badRequest, "", map[string]any{}},
		"no audience":               {with, badRequest, "", asking()},
		"a field of its own": {with, badRequest, "", map[string]any{
			audiencesKey: []string{forWorkload}, "workload": "workload_x",
		}},
	} {
		got, err := server.call(client, http.MethodPost, tokenPath, test.body, "Bearer "+test.token)
		if err != nil || cell(got) != test.want ||
			!strings.Contains(string(got.body), test.names) ||
			strings.Contains(string(got.body), "eyJ") {
			t.Errorf("%s: got %s %s %v, want %s", name, got, got.body, err, test.want)
		}
	}
}

// A failure of the database is a 503, and never a word about the token.
func TestWorkloadAPIDatabaseFails(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	mine := server.newHolder("studio").claims("")
	client := server.supervisor(mine.holder.token.bundle)
	token := mine.token()

	server.execute("workloads", "ALTER TABLE workload_instances RENAME TO workload_instances_gone")

	if got := server.renew(client, token, forWorkload); cell(got) != "503 DatabaseUnavailable" {
		t.Errorf("a renewal: %s %s", got, got.body)
	}

	got := mine.holder.reissue(mine.instance, 1)
	if cell(got) != "503 DatabaseUnavailable" {
		t.Errorf("a reissue: %s %s", got, got.body)
	}

	server.execute("workloads", "ALTER TABLE workload_instances_gone RENAME TO workload_instances")

	if got := server.renew(client, token, forWorkload); got.status != http.StatusOK {
		t.Errorf("afterwards: %s %s", got, got.body)
	}
}

// Never: a token for a supervisor without its record.
func TestWorkloadAPIReissueWithoutRecord(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	mine := server.newHolder("studio").claims("")

	server.execute("audit", `CREATE TRIGGER no_record BEFORE INSERT ON audit_events
		WHEN NEW.action = 'workload-tokens.reissue' BEGIN SELECT RAISE(ABORT, 'no room'); END`)

	got := mine.holder.reissue(mine.instance, 1)
	if cell(got) != "503 AuditUnavailable" || strings.Contains(string(got.body), "eyJ") {
		t.Errorf("a token without its record: %s %s", got, got.body)
	}

	server.execute("audit", "DROP TRIGGER no_record")
	mine.token()
}

// Never: a secret in a record. A search through all logs, audit records and errors
// finds no token and no certificate request.
func TestWorkloadAPINoSecretInARecord(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	member := server.newHolder("studio")
	mine := member.claims("")
	client := server.supervisor(member.token.bundle)
	token := mine.token()
	csr := server.request(newKey(t))

	ask := func(body any, authorization ...string) {
		t.Helper()

		_, err := server.call(client, http.MethodPost, tokenPath, body, authorization...)
		if err != nil {
			t.Fatal(err)
		}
	}

	ask(map[string]any{audiencesKey: []string{forWorkload}, csrKey: csr},
		"Bearer "+token)
	failEach(t, server, member, mine, token, csr, ask)
	searchRecords(t, server)
}

// failEach lets a renewal and a reissue fail in each way.
func failEach(
	t *testing.T, server *testServer, member *holder, mine claimed, token, csr string,
	ask func(body any, authorization ...string),
) {
	t.Helper()

	// A failure of each.
	ask(asking(forModels), "Bearer "+token)
	ask(asking(forWorkload), "Bearer "+token+"x")
	ask(asking(forWorkload), "Bearer "+token, "Bearer "+token)
	ask(certificateRequest(csr[:len(csr)/2]+"x"), "Bearer "+token)
	ask(map[string]string{csrKey: csr, "more": token}, "Bearer "+token)
	ask(map[string]any{audiencesKey: []string{token}}, "Bearer "+token)

	old := claimsOf(t, token)
	maps.Copy(old, map[string]any{vouchedClaim: 1})
	ask(asking(forWorkload), "Bearer "+server.signed(token, old))

	member.reissue(mine.instance, 0)
	mine.end()
	member.reissue(mine.instance, 1)
	ask(asking(forWorkload), "Bearer "+token)

	server.execute("workloads", "ALTER TABLE workload_instances RENAME TO workload_instances_gone")
	ask(certificateRequest(csr), "Bearer "+token)
	member.reissue(mine.instance, 1)
}

// searchRecords searches the log, the audit records and the refusals.
func searchRecords(t *testing.T, server *testServer) {
	t.Helper()

	// A record has no exported field, so an encoding of it would have none of its values.
	records := fmt.Sprintf("%+v", server.records())

	all := slices.Concat([]string{server.log.String(), records}, server.answers)
	for _, record := range server.reissueRecords() {
		all = append(all, strings.Join(record[:], " "))
	}

	// The log has both routes' failures of the database, so the search has something
	// to find them in.
	if strings.Count(all[0], "request failed") < 2 || len(server.secrets) < 5 {
		t.Errorf("%d secrets, and a log of %s", len(server.secrets), all[0])
	}

	for _, secret := range server.secrets {
		for _, text := range all {
			if strings.Contains(text, secret) {
				t.Errorf("%q has a secret %q", text, secret)
			}
		}
	}
}
