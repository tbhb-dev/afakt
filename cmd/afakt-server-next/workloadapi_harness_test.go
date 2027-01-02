// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Workloads that a worker of the tests' own claims on a running server, and a caller of
// its workload API.

package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/worker"
	"go.tbhb.dev/afakt/sdk/go/workload"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	guestMemory   = "8GiB"
	mainContainer = "main"
	noStore       = "no-store"
	audiencesKey  = "audiences"
	csrKey        = "certificateRequest"
	tokenPath     = "/v1/token"
	workloadsPath = "/api/v1/workloads"
	forWorkload   = "workload-api"
	forModels     = "llm"
	forAPI        = "api"
	instanceClaim = "https://afakt.internal/instance"
	vouchedClaim  = "https://afakt.internal/vouched_at"

	invalidProof = "401 InvalidToken"
	notCurrent   = "403 InstanceNotCurrent"
	tooOld       = "401 VouchTooOld"
	notAllowed   = "403 AudienceNotAllowed"
	badRequest   = "400 InvalidRequest"
)

func instancePath(instanceID, what string) string {
	return "/v1/workload-instances/" + instanceID + "/" + what
}

// holder is a worker that has joined, and also reports and claims on the worker API,
// with its certificate.
type holder struct {
	*joiner

	run, sequence int
	// instances are those that the worker has claimed and that still run, which
	// each report has to list.
	instances []worker.WorkerReportInstance
}

func (s *testServer) newHolder(name string) *holder {
	s.t.Helper()

	return &holder{joiner: s.joined(name), run: 1, sequence: 0, instances: nil}
}

// report sends a report of the worker, which says that it has room, and returns the
// reservations for it.
func (h *holder) report() []worker.WorkerReservation {
	t := h.server.t
	t.Helper()

	h.sequence++

	size := worker.WorkerResources{Cpus: 64, Memory: "256GiB", Workloads: 32}

	var report worker.WorkerReport

	report.Run, report.Sequence, report.Version = h.run, h.sequence, testVersion
	report.Labels = worker.WorkerReportLabels{
		Os: testOS, Architecture: testArch, Hypervisor: testHypervisor,
	}
	report.Capacity, report.Allocatable = size, size
	report.WorkloadOverhead = worker.WorkerOverhead{Memory: testOverhead}
	report.Conditions = []worker.WorkerReportCondition{{
		Type:   worker.WorkerReportConditionTypeReady,
		Status: worker.WorkerReportConditionStatusTrue, Reason: "",
	}}
	// Only a complete report gets a reservation.
	report.Instances = new(append([]worker.WorkerReportInstance{}, h.instances...))
	report.Complete = new(true)

	got, err := h.wire().ReportWorkerWithResponse(t.Context(), report)
	if err != nil || got.JSON200 == nil {
		t.Fatalf("report: %v", err)

		return nil
	}

	if got.JSON200.Reservations == nil {
		return nil
	}

	return *got.JSON200.Reservations
}

// claimed is a workload whose instance a worker has claimed.
type claimed struct {
	holder             *holder
	workload, instance string
	reservation        int
	// wire is the worker's client, made on the test's own goroutine.
	wire *worker.ClientWithResponses
}

// create makes a workload, with a model account if profile isn't empty.
func (s *testServer) create(profile string) workloads.Workload {
	s.t.Helper()

	return s.createWith(profile, nil)
}

// createWith makes a workload with these credentials in its spec.
func (s *testServer) createWith(
	profile string, credentials []workloads.WorkloadCredential,
) workloads.Workload {
	s.t.Helper()

	var spec workloads.WorkloadSpec

	spec.Type = workloads.WorkloadSpecTypeJob
	spec.Resources = workloads.WorkloadResources{Vcpus: 2, Memory: guestMemory}
	spec.Containers = []workloads.WorkloadContainer{{
		Name: mainContainer, Image: "alpine@sha256:" + strings.Repeat("1", 64),
		Command: []string{"sleep"}, Stdin: nil, StdinContent: nil,
	}}

	if profile != "" {
		spec.LlmProfile = &profile
	}

	if credentials != nil {
		spec.Credentials = &credentials
	}

	content, err := json.Marshal(spec)
	if err != nil {
		s.t.Fatal(err)
	}

	got := s.adminWith(http.MethodPost, workloadsPath, content)

	var created workloads.Workload

	err = json.Unmarshal(got.body, &created)
	if err != nil || got.status != http.StatusCreated {
		s.t.Fatalf("create a workload: %s %s", got, got.body)
	}

	return created
}

// claims creates a workload that the worker claims.
func (h *holder) claims(profile string) claimed {
	h.server.t.Helper()

	return h.takes(h.server.create(profile))
}

// takes claims the first instance of a workload.
func (h *holder) takes(created workloads.Workload) claimed {
	t := h.server.t
	t.Helper()

	reservation := 0

	for deadline := time.Now().Add(startLimit); reservation == 0; {
		for _, offer := range h.report() {
			if offer.Instance == created.FirstInstanceID {
				reservation = offer.Reservation
			}
		}

		if time.Now().After(deadline) {
			t.Fatalf("no reservation for %s", created.FirstInstanceID)
		}
	}

	wire := h.wire()

	got, err := wire.ClaimInstanceWithResponse(t.Context(),
		created.FirstInstanceID, claimBody(h.run, reservation))
	if err != nil || got.JSON200 == nil || got.JSON200.Receipt == nil {
		t.Fatalf("claim: %v", err)
	}

	h.instances = append(h.instances, worker.WorkerReportInstance{
		Id: created.FirstInstanceID, Reservation: reservation,
		Phase: worker.WorkerReportInstancePhaseRunning, StartedAt: nil, Progress: nil,
	})

	return claimed{
		holder: h, workload: created.Id, instance: created.FirstInstanceID,
		reservation: reservation, wire: wire,
	}
}

// end confirms that the instance is gone, as its worker does: it sends the end again
// until the server answers. Any goroutine of the test may call it.
func (c claimed) end() {
	t := c.holder.server.t
	t.Helper()

	at := time.Now().UTC().Format(time.RFC3339)
	stream := worker.InstanceStreamResult{Size: 0, Missing: false}
	result := worker.InstanceResult{
		ExitCode: new(0), StartedAt: &at, FinishedAt: &at, Reason: nil,
		Stdout: stream, Stderr: stream,
	}

	report := worker.InstanceEndReport{
		Run: c.holder.run, Reservation: c.reservation, Result: result, CreationMarker: true,
		PatchFailure: nil,
	}

	ctx, cancel := context.WithTimeout(t.Context(), startLimit)
	defer cancel()

	for {
		got, err := c.wire.ConfirmInstanceEndWithResponse(ctx, c.instance, report)
		// The SDK returns an answer that isn't a success as an error.
		if refused, answered := errors.AsType[*sdk.Error](err); answered {
			t.Errorf("end: %d %s", refused.Status, refused.Body)

			return
		}

		if err == nil {
			if got.JSON200 == nil {
				t.Errorf("end: %d %s", got.StatusCode(), got.Body)

				return
			}

			break
		}

		if ctx.Err() != nil {
			t.Errorf("end: no answer within %s: %v", startLimit, err)

			return
		}

		time.Sleep(100 * time.Millisecond)
	}

	c.holder.instances = slices.DeleteFunc(
		c.holder.instances,
		func(one worker.WorkerReportInstance) bool {
			return one.Id == c.instance
		},
	)
}

// reissue asks the worker API for a token of the instance, as the worker.
func (h *holder) reissue(instanceID string, run int) answer {
	h.server.t.Helper()

	got := h.server.must(h.held(), http.MethodPost, instancePath(instanceID, "reissue"),
		worker.ReissueRequest{Run: run})

	// A token that leaves the server is in no record.
	if got.status == http.StatusOK {
		h.server.answers = h.server.answers[:len(h.server.answers)-1]
		h.server.keep(got.body)
	}

	return got
}

// keep notes every token in an answer that succeeds, for the search of the records.
func (s *testServer) keep(body []byte) {
	s.t.Helper()

	var given struct {
		Token  string `json:"token"`
		Tokens []struct {
			Token string `json:"token"`
		} `json:"tokens"`
	}

	err := json.Unmarshal(body, &given)
	if err != nil {
		s.t.Fatal(err)
	}

	if given.Token != "" {
		s.secrets = append(s.secrets, given.Token)
	}

	for _, one := range given.Tokens {
		s.secrets = append(s.secrets, one.Token)
	}
}

// token is a new token of the workload API for the instance, from its worker.
func (c claimed) token() string {
	t := c.holder.server.t
	t.Helper()

	got := c.holder.reissue(c.instance, c.holder.run)

	var given worker.ReissueAnswer

	err := json.Unmarshal(got.body, &given)
	if err != nil || got.status != http.StatusOK {
		t.Fatalf("reissue: %s %s", got, got.body)
	}

	return string(given.Token)
}

// supervisor is a client of the workload API, which keeps its connection and accepts
// only the server's own certificate.
func (s *testServer) supervisor(bundle spiffe.Bundle) *http.Client {
	s.t.Helper()

	return s.client(bundle, nil)
}

// call sends a request to the workload API, with a JSON body unless body is nil.
func (s *testServer) call(
	client *http.Client, method, path string, body any, authorization ...string,
) (answer, error) {
	s.t.Helper()

	base := s.address
	s.address = s.workloads

	defer func() { s.address = base }()

	got, err := s.send(client, method, path, body, authorization...)
	if err == nil && got.status == http.StatusOK {
		s.answers = s.answers[:len(s.answers)-1]
		s.keep(got.body)
	}

	return got, err
}

// credentials asks the workload API for the credentials of an instance.
func (s *testServer) credentials(
	client *http.Client, instanceID string, authorization ...string,
) answer {
	s.t.Helper()

	got, err := s.call(client, http.MethodGet, instancePath(instanceID, "credentials"), nil,
		authorization...)
	if err != nil {
		s.t.Fatal(err)
	}

	return got
}

// renew asks for these audiences with a token.
func (s *testServer) renew(client *http.Client, token string, audiences ...string) answer {
	s.t.Helper()

	got, err := s.call(client, http.MethodPost, tokenPath, asking(audiences...), "Bearer "+token)
	if err != nil {
		s.t.Fatal(err)
	}

	return got
}

// asking is the body of a request for these audiences.
func asking(audiences ...string) map[string]any {
	return map[string]any{audiencesKey: audiences}
}

// issued reads the answer of a request for tokens.
func issued(t *testing.T, got answer) workload.TokenAnswer {
	t.Helper()

	var given workload.TokenAnswer

	err := json.Unmarshal(got.body, &given)
	if err != nil || got.status != http.StatusOK {
		t.Fatalf("no tokens in %s %s: %v", got, got.body, err)
	}

	return given
}

// newToken is the new token for the workload API in the answer to a renewal.
func newToken(t *testing.T, got answer) string {
	t.Helper()

	given := issued(t, got)
	if len(given.Tokens) == 0 {
		t.Fatalf("no token in %s", got.body)
	}

	return string(given.Tokens[0].Token)
}

// claimsOf reads what a token says, without a check of it.
func claimsOf(t *testing.T, token string) map[string]any {
	t.Helper()

	return partOf(t, token, 1)
}

func partOf(t *testing.T, token string, part int) map[string]any {
	t.Helper()

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatal("not a token")
	}

	data, err := base64.RawURLEncoding.DecodeString(parts[part])
	if err != nil {
		t.Fatal(err)
	}

	fields := map[string]any{}

	err = json.Unmarshal(data, &fields)
	if err != nil {
		t.Fatal(err)
	}

	return fields
}

// signed signs claims with the server's present token key, which no route does for
// claims of a test's own. like is a token of the server's, for the key's ID.
func (s *testServer) signed(like string, claims map[string]any) string {
	s.t.Helper()

	header := partOf(s.t, like, 0)

	keyID, ok := header["kid"].(string)
	if !ok {
		s.t.Fatal("the token has no key's ID")
	}

	kept, err := s.keys.ReadServerKey(s.t.Context(), "token-"+keyID)
	if err != nil {
		s.t.Fatal(err)
	}

	block, _ := pem.Decode(kept.Reveal())
	if block == nil {
		s.t.Fatal("the token key isn't PEM")

		return ""
	}

	key, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		s.t.Fatal(err)
	}

	token := spiffetest.Sign(s.t, key, header, claims).Reveal()
	s.secrets = append(s.secrets, token)

	return token
}

// certificateRequest is the body of a request for a certificate alone.
func certificateRequest(csr string) map[string]any {
	return map[string]any{csrKey: csr}
}

// showing is a supervisor's client that also has a certificate to show.
func (s *testServer) showing(
	bundle spiffe.Bundle, certificate *tls.Certificate, requested *int,
) *http.Client {
	s.t.Helper()

	client := s.client(bundle, certificate)

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		s.t.Fatal("no transport")
	}

	show := transport.TLSClientConfig.GetClientCertificate
	transport.TLSClientConfig.GetClientCertificate = func(
		info *tls.CertificateRequestInfo,
	) (*tls.Certificate, error) {
		*requested++

		return show(info)
	}

	return client
}

// reissueRecords are the audit records of tokens for supervisors, the oldest first.
func (s *testServer) reissueRecords() [][4]string {
	s.t.Helper()

	rows, err := s.querier("audit").QueryContext(s.t.Context(), `SELECT worker_id,
		workload_instance_id, token_jti, address FROM audit_events
		WHERE action='workload-tokens.reissue' ORDER BY sequence`)
	if err != nil || rows == nil {
		s.t.Fatal(err)

		return nil
	}

	defer func() { _ = rows.Close() }()

	var found [][4]string

	for rows.Next() {
		var one [4]string

		err = rows.Scan(&one[0], &one[1], &one[2], &one[3])
		if err != nil {
			s.t.Fatal(err)
		}

		found = append(found, one)
	}

	err = rows.Err()
	if err != nil {
		s.t.Fatal(err)
	}

	return found
}

// sameButForTheTrace says whether two answers are equal byte for byte, apart from the
// ID of each request.
func sameButForTheTrace(one, other answer) bool {
	strip := func(body []byte) []byte {
		problem := map[string]any{}

		_ = json.Unmarshal(body, &problem)

		traceID, ok := problem["traceID"].(string)
		if !ok || len(traceID) != 32 {
			return body
		}

		return bytes.ReplaceAll(body, []byte(traceID), nil)
	}

	return one.status == other.status && bytes.Equal(strip(one.body), strip(other.body))
}
