// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Never: a proof that works on another route of the worker API or the workload API.

package main

import (
	"crypto/tls"
	"net/http"
	"strconv"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

// The columns of the table, in the RFC's order.
const (
	asJoinHeader = iota
	asJoinStatement
	asRenewal
	asRest
	asReissue
	workerColumns
)

const (
	createdCell = "201 "
	okCell      = "200 "
	noHandshake = "no handshake"

	refusedHeader    = "401 " + invalidToken
	refusedStatement = "401 " + invalidStatement
	refusedCert      = "401 " + invalidCertificate
	noSuchInstance   = "404 NotFound"

	testInstanceID = "workload_instance_01kc000000e00800000000000a"
)

// Never: a proof that works on another route. This is each cell of RFC 0023's table
// "Each pair" for the worker API.
func TestWorkerAPIEachPair(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	pairs := new(pairs)
	pairs.server, pairs.old, pairs.workload = server, server.joined("old"), testInstance

	for _, row := range pairs.rows() {
		for column, want := range row.want {
			pairs.cell(row, column, want)
		}
	}

	pairs.twoProofs()
	pairs.certificateBesideJoin()
}

// Never: a proof that works on another route. These are the columns of the workload
// API and of its route for models. On each, only a token for it works.
func TestWorkloadAPIEachPair(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	member := server.newHolder("old")
	mine := member.claims("claude-code:primary")
	pairs := new(pairs)
	pairs.server, pairs.old, pairs.workload = server, member.joiner, mine.workload

	for _, row := range pairs.rows() {
		pairs.atWorkloadAPI(row)
	}
}

// atWorkloadAPI shows the proof of a row to the workload API.
func (p *pairs) atWorkloadAPI(row pairRow) {
	server := p.server
	t := server.t
	t.Helper()

	member := p.next()
	requested := 0
	client := server.supervisor(member.token.bundle)

	if row.certificate != nil {
		client = server.showing(member.token.bundle, row.certificate(member), &requested)
	}

	var header []string
	if proof := row.proof(member); proof != "" {
		header = []string{"Bearer " + proof}
	}

	got, err := server.call(client, http.MethodPost, tokenPath, asking(forWorkload), header...)

	want := row.atWorkload
	if want == "" {
		want = invalidProof
	}

	judge(t, row.name+" at the workload API", want, got, err)

	// Past the check of the caller, this request is refused for its form, with 400.
	got, err = server.call(client, http.MethodPost, modelPath, nil, header...)

	wantStatus, wantCode := http.StatusUnauthorized, tokenInvalid
	if row.models {
		wantStatus, wantCode = http.StatusBadRequest, ""
	}

	if err != nil || got.status != wantStatus || got.header.Get(gatewayCode) != wantCode {
		t.Errorf("%s at the route for models: %s %v, want %d %q", row.name, got, err,
			wantStatus, wantCode)
	}

	if requested != 0 {
		t.Errorf("%s: the workload API asked for a certificate", row.name)
	}
}

func columns() []string {
	return []string{
		"the header of a join", "the statement of a join", "the proof of a renewal",
		"the proof of another route", "the proof of a reissue",
	}
}

type pairs struct {
	server *testServer
	old    *joiner // A worker that has joined.
	// workload is the one that the tokens of workloads name.
	workload string
	number   int
}

// pairRow is something that somebody shows, and what each column answers to it.
type pairRow struct {
	name string
	// proof is the token or statement that's shown with the join of this worker.
	proof func(member *joiner) string
	// certificate is what the connection shows, or nil.
	//exhaustruct:optional
	certificate func(member *joiner) *tls.Certificate
	want        [workerColumns]string
	// atWorkload is what the workload API answers, or empty for a refused proof.
	//exhaustruct:optional
	atWorkload string
	// models says whether the route for models takes it.
	//exhaustruct:optional
	models bool
	// oldKey has the join register the lasting key of the worker that has joined, so
	// that the signature of its statement fits, and only the subject doesn't.
	//exhaustruct:optional
	oldKey bool
}

func cell(got answer) string { return strconv.Itoa(got.status) + " " + got.code }

func (p *pairs) workloadToken(audience identity.Audience) func(*joiner) string {
	return func(*joiner) string {
		var wanted identity.WorkloadToken

		wanted.WorkloadID, wanted.Instance, wanted.Audience = p.workload, 1, audience
		if audience == identity.AudienceWorkloadAPI {
			wanted.VouchedAt = time.Now()
		}

		signed, err := p.server.issuer.WorkloadToken(p.server.t.Context(), wanted)
		if err != nil {
			p.server.t.Fatal(err)
		}

		return string(signed.Value.Reveal())
	}
}

// rows are the table's rows: the tokens and statements, and then the certificates.
func (p *pairs) rows() []pairRow {
	return append(p.proofRows(), p.certificateRows()...)
}

func nothing(*joiner) string { return "" }

func (p *pairs) proofRows() []pairRow {
	refused := [workerColumns]string{
		refusedHeader, refusedStatement, refusedStatement, refusedCert, refusedCert,
	}
	words := func(word string) func(*joiner) string {
		return func(*joiner) string { return word }
	}

	return []pairRow{
		{
			name:  "a join token",
			proof: func(member *joiner) string { return member.token.JoinToken },
			want: [workerColumns]string{
				createdCell, refusedStatement, refusedStatement, refusedCert, refusedCert,
			},
		},
		{
			name:  "the statement of a join",
			proof: func(member *joiner) string { return member.joinStatement() },
			want: [workerColumns]string{
				refusedHeader, createdCell, refusedStatement, refusedCert, refusedCert,
			},
		},
		{
			name: "the statement of a renewal",
			proof: func(member *joiner) string {
				// Signed with the lasting key of the worker that it names.
				return p.old.statement(p.old.workerSubject(), member.csr, time.Now())
			},
			want: [workerColumns]string{
				refusedHeader, refusedStatement, okCell, refusedCert, refusedCert,
			},
			// Else the other lasting key would refuse it in a join too.
			oldKey: true,
		},
		{
			name:  "a token for the workload API",
			proof: p.workloadToken(identity.AudienceWorkloadAPI), want: refused,
			atWorkload: okCell,
		},
		{
			name:  "a token for the models",
			proof: p.workloadToken(identity.AudienceModels),
			want:  refused, models: true,
		},
		{name: "a token for the API", proof: p.workloadToken(identity.AudienceAPI), want: refused},
		{name: "a token with two audiences", proof: p.twoAudiences, want: refused},
		{name: "a person's access token", proof: words("afakt_at_made0up"), want: refused},
		{
			name:  "a placeholder of a guest",
			proof: words("afakt_placeholder_made0up"),
			want:  refused,
		},
	}
}

// twoAudiences is a token that would work at the workload API, but for its second
// audience. No route of the server signs one.
func (p *pairs) twoAudiences(member *joiner) string {
	good := p.workloadToken(identity.AudienceWorkloadAPI)(member)
	claims := claimsOf(p.server.t, good)

	audiences, ok := claims["aud"].([]any)
	if !ok {
		p.server.t.Fatal("no audience")
	}

	domain := "spiffe://" + member.token.domain.String()
	claims["aud"] = append(audiences, domain+"/service/llm")

	return p.server.signed(good, claims)
}

func (p *pairs) certificateRows() []pairRow {
	handshake := [workerColumns]string{
		noHandshake, noHandshake, noHandshake, noHandshake, noHandshake,
	}

	return []pairRow{
		{
			name: "a worker's certificate", proof: nothing,
			certificate: func(*joiner) *tls.Certificate { return p.old.certificate },
			want: [workerColumns]string{
				refusedHeader, refusedStatement, okCell, okCell, noSuchInstance,
			},
		},
		{
			name: "a workload's certificate", proof: nothing,
			certificate: p.workloadCertificate, want: handshake,
		},
		{
			name: "the server's certificate", proof: nothing,
			certificate: func(*joiner) *tls.Certificate {
				own, err := p.server.issuer.ServerCertificate(p.server.t.Context())
				if err != nil {
					p.server.t.Fatal(err)
				}

				return own
			},
			want: handshake,
		},
	}
}

func (p *pairs) workloadCertificate(member *joiner) *tls.Certificate {
	signed, err := p.server.issuer.WorkloadCertificate(
		p.server.t.Context(), testInstance, secretBytes(member.csr),
	)
	if err != nil || signed == nil {
		p.server.t.Fatal(err)

		return nil
	}

	return presented(signed.Raw, member.key, signed)
}

// next is a worker with a token of its own, for one cell.
func (p *pairs) next() *joiner {
	p.number++

	return p.server.newJoiner(p.server.newToken(), "cell-"+strconv.Itoa(p.number))
}

// cell shows the proof of a row in the place of a column.
func (p *pairs) cell(row pairRow, column int, want string) {
	server := p.server
	t, name := server.t, row.name+" as "+columns()[column]
	member := p.next()

	t.Helper()

	if row.oldKey {
		member.lasting, member.public = p.old.lasting, p.old.public
	}

	var certificate *tls.Certificate
	if row.certificate != nil {
		certificate = row.certificate(member)
	}

	client := server.client(member.token.bundle, certificate)
	proof := row.proof(member)

	var header []string
	if proof != "" {
		header = []string{"Bearer " + proof}
	}

	var (
		got answer
		err error
	)

	switch column {
	case asJoinHeader:
		got, err = server.send(client, http.MethodPost, joinPath,
			member.joinBody(member.joinStatement()), header...)
	case asJoinStatement:
		got, err = server.send(client, http.MethodPost, joinPath, member.joinBody(proof),
			"Bearer "+member.token.JoinToken)
	case asRenewal:
		got, err = server.send(client, http.MethodPost, renewPath,
			worker.RenewalRequest{CertificateRequest: member.csr}, header...)
	case asReissue:
		got, err = server.send(client, http.MethodPost, instancePath(testInstanceID, "reissue"),
			worker.ReissueRequest{Run: 1}, header...)
	default:
		got, err = server.send(client, http.MethodGet, whoamiPath, nil, header...)
	}

	judge(t, name, want, got, err)
}

// judge compares what a cell got with what it wants.
func judge(t *testing.T, name, want string, got answer, err error) {
	t.Helper()

	switch {
	case want == noHandshake:
		// TLS 1.3 judges a client's certificate after the client is done, so the
		// client sees an alert or a closed connection, and never an answer.
		if err == nil {
			t.Errorf("%s: got %s, want no handshake", name, got)
		}
	case err != nil:
		t.Errorf("%s: %v", name, err)
	case cell(got) != want:
		t.Errorf("%s: got %q, want %q: %s", name, cell(got), want, got.body)
	}
}

// A renewal with both proofs fails, also when each would do.
func (p *pairs) twoProofs() {
	t := p.server.t
	t.Helper()

	body, csr := p.old.renewal()

	got := p.server.must(p.old.held(), http.MethodPost, renewPath, body,
		"Bearer "+p.old.statement(p.old.workerSubject(), csr, time.Now()))
	if !got.is(http.StatusUnauthorized, "TooManyProofs") {
		t.Errorf("got %s", got)
	}
}

// A join takes its two parts, whatever certificate the connection has.
func (p *pairs) certificateBesideJoin() {
	t := p.server.t
	t.Helper()

	member := p.next()

	got, err := member.sendJoin(p.old.held())
	if err != nil || got.status != http.StatusCreated {
		t.Errorf("got %s, %v", got, err)
	}
}
