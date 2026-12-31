// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// Only a use of the lasting key has a record, and without it no certificate leaves.
func TestRecordOfEachUseOfTheLastingKey(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	old := world.known(oldWorker)
	csr := world.request()
	body := renewal(csr.text)
	held := client(t, server, world.identity("/worker/"+oldWorker))
	bare := client(t, server, nil)

	byCertificate := world.send(held, http.MethodPost, server.URL+"/v1/token", body)
	if byCertificate.status != http.StatusOK || len(world.issued) > 0 {
		t.Fatalf("by certificate: got %s with records %v", byCertificate, world.issued)
	}

	world.noRecords = errBroken
	statement := "Bearer " + world.statement(oldWorker, old, csr)

	got := world.send(bare, http.MethodPost, server.URL+"/v1/token", body, statement)
	if got.String() != "503 AuditUnavailable" || strings.Contains(string(got.body), "CERTIFICATE") {
		t.Fatalf("without its record: got %s: %s", got, got.body)
	}

	world.noRecords = nil

	got = world.send(bare, http.MethodPost, server.URL+"/v1/token", body, statement)
	if got.status != http.StatusOK ||
		!slices.Equal(world.issued, []string{oldWorker + " 127.0.0.1"}) {
		t.Errorf("by statement: got %s with records %v", got, world.issued)
	}
}

// A refused proof has a record at the join and at a renewal. Elsewhere, only a
// certificate that the server didn't issue has one, with a warning.
func TestRecordsOfRefusedProofs(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	old := world.known(oldWorker)
	key, csr := world.lasting(), world.request()
	bare := client(t, server, nil)
	held := client(t, server, world.identity("/worker/"+oldWorker))

	world.send(bare, http.MethodGet, server.URL+"/v1/whoami", nil)
	world.send(held, http.MethodGet, server.URL+"/v1/whoami", nil)

	if len(world.refusals) > 0 {
		t.Errorf("records of %v", world.refusals)
	}

	world.send(bare, http.MethodPost, server.URL+"/v1/join",
		joinBody("studio", key, csr, world.statement(joinID, key, csr)), "Bearer a.b.c")
	world.send(held, http.MethodPost, server.URL+"/v1/token", renewal(csr.text),
		"Bearer "+world.statement(oldWorker, old, csr))

	world.unlisted = true

	got := world.send(held, http.MethodGet, server.URL+"/v1/whoami", nil)
	if got.status != http.StatusUnauthorized || got.code != "InvalidCertificate" {
		t.Errorf("an unlisted certificate: got %s", got)
	}

	want := []string{
		joinPath + " proof 127.0.0.1",
		renewalPath + " two-proofs 127.0.0.1",
		"GET /v1/whoami certificate-not-issued 127.0.0.1",
	}
	if !slices.Equal(world.refusals, want) {
		t.Errorf("records of %v, want %v", world.refusals, want)
	}

	logs := world.logs.String()
	if !strings.Contains(logs, "level=WARN") || !strings.Contains(logs, "didn't issue") {
		t.Errorf("no warning in %s", logs)
	}
}

// Only the owner of the lasting key learns that somebody removed its worker.
func TestRemovedWorkerIsUnknownToOthers(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	world.known(oldWorker)
	world.removed[oldWorker] = true
	other, csr := world.lasting(), world.request()
	using := client(t, server, nil)
	stranger := "worker_01jsssssssssssssssssssssss"

	for name, workerID := range map[string]string{"removed": oldWorker, "unknown": stranger} {
		got := world.send(using, http.MethodPost, server.URL+"/v1/token", renewal(csr.text),
			"Bearer "+world.statement(workerID, other, csr))
		if got.String() != noStatement {
			t.Errorf("a wrong signature for the %s worker: got %s", name, got)
		}
	}
}

// A refusal whose record fails still refuses, and says why the answer differs.
func TestRefusalWithoutItsRecord(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	key, csr := world.lasting(), world.request()
	world.noRecords = errBroken

	got := world.send(client(t, server, nil), http.MethodPost, server.URL+"/v1/join",
		joinBody("studio", key, csr, world.statement(joinID, key, csr)), "Bearer a.b.c")
	if got.String() != "503 AuditUnavailable" || world.created > 0 {
		t.Errorf("got %s with %d workers", got, world.created)
	}

	if logs := world.logs.String(); !strings.Contains(logs, errBroken.Error()) {
		t.Errorf("the log doesn't say why: %s", logs)
	}

	world.noSecrets()
}
