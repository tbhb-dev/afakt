// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Never: a route that forgets the certificate, a worker that acts for another, and
// two programs of one worker that both get work.

package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io/fs"
	"maps"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/api"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

const (
	runSuperseded = "RunSuperseded"
	notFound      = "NotFound"
	reportRoute   = "/v1/worker-reports"
	unknownID     = "workload_instance_01kc000000e00800000000000f"
	partDigest    = "sha256:2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
)

// workerRoutes reads the method and path of each route of the worker API from its
// API files.
func workerRoutes(t *testing.T) []string {
	t.Helper()

	read := func(name string) string {
		data, err := fs.ReadFile(api.WorkerRoutes, name)
		if err != nil {
			t.Fatal(err)
		}

		return string(data)
	}
	listed := regexp.MustCompile(`(?m)^  (/v1/\S+): \{\$ref: \./(paths/\S+)\}`)
	method := regexp.MustCompile(`(?m)^(get|put|post|delete|patch|head|options):`)

	var routes []string

	for _, entry := range listed.FindAllStringSubmatch(read("worker/v1/index.yaml"), -1) {
		file := read(path.Join("worker/v1", entry[2]))
		for _, found := range method.FindAllStringSubmatch(file, -1) {
			routes = append(routes, strings.ToUpper(found[1])+" "+entry[1])
		}
	}

	slices.Sort(routes)

	return routes
}

// provenRoutes are the routes that a worker's certificate alone proves, and the two
// with proofs of their own. A new route of the API files fails the test until it's
// here.
func provenRoutes() []string {
	const instance = "/v1/workload-instances/{id}/"

	routes := []string{
		"GET " + instance + "input",
		"GET " + instance + "preparation",
		"GET " + whoamiPath,
		"POST " + joinPath,
		"POST " + renewPath,
		"POST " + reportRoute,
		"POST " + instance + "claim",
		"POST " + instance + "end",
		"POST " + instance + "outcome",
		"POST " + instance + "output",
		"POST " + instance + "refusal",
	}
	slices.Sort(routes)

	return routes
}

// target is the address of a route for this instance, with every parameter that any
// route has.
func target(route, instance string, run, reservation int) (string, string) {
	method, address, _ := strings.Cut(route, " ")
	address = strings.Replace(address, "{id}", instance, 1)

	if strings.Contains(route, "{id}") {
		address += "?run=" + strconv.Itoa(run) + "&reservation=" + strconv.Itoa(reservation)
	}

	if strings.HasSuffix(route, "/output") {
		address += "&stream=Stdout&offset=0&digest=" + partDigest
	}

	return method, address
}

// Never: a route that forgets the certificate.
func TestWorkerAPIEveryRouteChecksItsCaller(t *testing.T) {
	t.Parallel()

	routes := workerRoutes(t)
	if !slices.Equal(routes, provenRoutes()) {
		t.Fatalf("the worker API has the routes %q, and this test calls %q", routes,
			provenRoutes())
	}

	server := startWorkerAPI(t)
	member, gone := server.joined("studio"), server.joined("gone")
	server.remove(gone.id)

	callers := map[string]*tls.Certificate{
		"no certificate": nil,
		"a workload's":   server.workloadCertificate(),
		"the server's":   server.ownCertificate(),
		"removed":        gone.certificate,
	}

	for _, route := range routes {
		method, address := target(route, testInstance, 1, 1)

		var body any
		if method == http.MethodPost {
			body = map[string]any{}
		}

		for _, name := range slices.Sorted(maps.Keys(callers)) {
			certificate := callers[name]
			client := server.client(member.token.bundle, certificate)

			got, err := server.send(client, method, address, body)
			if err != nil {
				// The server ends the handshake of a certificate that isn't a worker's.
				// TLS 1.3 judges a client's certificate after the client is done, so the
				// client sees an alert or a closed connection.
				if name != "a workload's" && name != "the server's" {
					t.Errorf("%s with %s certificate: %v", route, name, err)
				}

				continue
			}

			want := map[string]answer{
				"no certificate": refusalOf(http.StatusUnauthorized, invalidCertificate),
				"a workload's":   refusalOf(http.StatusUnauthorized, invalidCertificate),
				"the server's":   refusalOf(http.StatusUnauthorized, invalidCertificate),
				"removed":        refusalOf(http.StatusForbidden, workerRemoved),
			}[name]

			// The two routes with proofs of their own ask for those.
			switch {
			case route == "POST "+joinPath && (name == "no certificate" || name == "removed"):
				want = refusalOf(http.StatusUnauthorized, invalidToken)
			case route == "POST "+renewPath && name == "no certificate":
				want = refusalOf(http.StatusUnauthorized, invalidStatement)
			}

			if !got.is(want.status, want.code) {
				t.Errorf("%s with %s certificate: %s, want %s", route, name, got, want)
			}
		}
	}

	// The server answered none of them because of the caller, and not because it's gone.
	got := server.must(member.held(), http.MethodGet, whoamiPath, nil)
	if got.status != http.StatusOK {
		t.Errorf("a worker's own certificate: %s %s", got, got.body)
	}
}

func refusalOf(status int, code string) answer {
	var want answer

	want.status, want.code = status, code

	return want
}

// workloadCertificate is a certificate that the authority signed for a workload.
func (s *testServer) workloadCertificate() *tls.Certificate {
	s.t.Helper()

	key := newKey(s.t)
	csr := s.request(key)

	leaf, err := s.issuer.WorkloadCertificate(s.t.Context(), testInstance, secretBytes(csr))
	if err != nil || leaf == nil {
		s.t.Fatal(err)

		return nil // For the nil analyzer.
	}

	return presented(leaf.Raw, key, leaf)
}

// ownCertificate is the server's certificate with its key.
func (s *testServer) ownCertificate() *tls.Certificate {
	s.t.Helper()

	shown, err := s.certificate()
	if err != nil {
		s.t.Fatal(err)
	}

	leaf, err := x509.ParseCertificate(shown.Certificate[0])
	if err != nil {
		s.t.Fatal(err)
	}

	own := *shown
	own.Leaf = leaf

	return &own
}

// reportOf is a ready worker's report of this run.
func reportOf(run, sequence int, instances ...worker.WorkerReportInstance) worker.WorkerReport {
	size := worker.WorkerResources{Cpus: 4, Memory: "16GiB", Workloads: 1}
	listed := append([]worker.WorkerReportInstance{}, instances...)
	complete := true

	return worker.WorkerReport{
		Run: run, Sequence: sequence, Version: testVersion,
		Labels: worker.WorkerReportLabels{
			Os: "linux", Architecture: "amd64", Hypervisor: "cloud-hypervisor",
		},
		Capacity: size, Allocatable: size,
		WorkloadOverhead: worker.WorkerOverhead{Memory: "512MiB"},
		Conditions: []worker.WorkerReportCondition{{
			Type:   worker.WorkerReportConditionTypeReady,
			Status: worker.WorkerReportConditionStatusTrue, Reason: "",
		}},
		Instances: &listed, Complete: &complete, Control: nil,
	}
}

// reserved creates a workload, and reports until the worker has its reservation.
func (s *testServer) reserved(client *http.Client, run, sequence int) (string, int) {
	s.t.Helper()

	workload := s.createWorkload()
	got := s.must(client, http.MethodPost, reportRoute, reportOf(run, sequence))

	var offered worker.WorkerReportAnswer

	decode(s.t, got, &offered)

	if offered.Reservations == nil || len(*offered.Reservations) != 1 ||
		(*offered.Reservations)[0].Instance != workload.FirstInstanceID {
		s.t.Fatalf("report: %s %s", got, got.body)
	}

	return workload.FirstInstanceID, (*offered.Reservations)[0].Reservation
}

func claimBody(run, reservation int) worker.InstanceClaimRequest {
	return worker.InstanceClaimRequest{Run: run, Reservation: reservation}
}

func claimPath(instance string) string { return "/v1/workload-instances/" + instance + "/claim" }

// rows is each row of the instances and of their output, as text.
func (s *testServer) rows() string {
	s.t.Helper()

	var all strings.Builder

	for _, query := range []string{
		`SELECT id || state || COALESCE(worker_id,'') || reservation_no || revision ||
			COALESCE(claimed_at,'') || COALESCE(outcome,'') || COALESCE(exit_code,-1)
			FROM workload_instances ORDER BY id`,
		`SELECT instance_id || stream || complete_size || is_missing || COALESCE(sealed_at,'')
			FROM workload_outputs ORDER BY instance_id, stream`,
	} {
		rows, err := s.querier("workloads").QueryContext(s.t.Context(), query)
		if err != nil || rows == nil {
			s.t.Fatal(err)

			return ""
		}

		for rows.Next() {
			var row string

			err = rows.Scan(&row)
			if err != nil {
				s.t.Fatal(err)
			}

			all.WriteString(row + "\n")
		}

		if rows.Err() != nil {
			s.t.Fatal(rows.Err())
		}

		_ = rows.Close()
	}

	return all.String()
}

// Never: a worker that acts for another. Each route of an instance answers another
// worker as if the instance didn't exist, and changes nothing.
func TestWorkerAPINoWorkerActsForAnother(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	one, two := server.joined("one"), server.joined("two")
	mine, theirs := one.held(), two.held()

	instance, reservation := server.reserved(mine, 1, 1)
	// The other worker is as ready, so only the owner keeps it from the instance.
	server.must(theirs, http.MethodPost, reportRoute, reportOf(1, 1))

	reserved := server.rows()
	server.strangers(theirs, one.id, instance, reservation)

	if after := server.rows(); after != reserved {
		t.Errorf("a stranger changed a reserved instance:\n%s\n%s", reserved, after)
	}

	got := server.must(mine, http.MethodPost, claimPath(instance), claimBody(1, reservation))
	if got.status != http.StatusOK {
		t.Fatalf("claim: %s %s", got, got.body)
	}

	claimed := server.rows()
	server.strangers(theirs, one.id, instance, reservation)
	// Nor does its report of the other's instance.
	server.must(theirs, http.MethodPost, reportRoute, reportOf(1, 2, worker.WorkerReportInstance{
		Id: instance, Reservation: reservation, Phase: worker.WorkerReportInstancePhaseRunning,
		StartedAt: nil, Progress: nil,
	}))

	if after := server.rows(); after != claimed {
		t.Errorf("a stranger changed a claimed instance:\n%s\n%s", claimed, after)
	}
}

// strangers calls each route of an instance that isn't the caller's, and compares
// with the answer for an instance that doesn't exist.
func (s *testServer) strangers(
	client *http.Client, owner, instance string, reservation int,
) {
	s.t.Helper()

	result := worker.InstanceResult{
		ExitCode: new(0), Reason: nil, StartedAt: nil, FinishedAt: nil,
		Stdout: worker.InstanceStreamResult{Size: 0, Missing: false},
		Stderr: worker.InstanceStreamResult{Size: 0, Missing: false},
	}
	bodies := map[string]any{
		"claim": claimBody(1, reservation),
		"refusal": worker.InstanceRefusal{
			Run: 1, Reservation: reservation, Reason: "DiskFull", Message: nil,
		},
		"outcome": worker.InstanceOutcomeReport{Run: 1, Reservation: reservation, Result: result},
		"end": worker.InstanceEndReport{
			Run: 1, Reservation: reservation, Result: result, CreationMarker: true,
		},
		"output": nil, "input": nil, "preparation": nil,
	}

	for _, route := range provenRoutes() {
		if !strings.Contains(route, "{id}") {
			continue
		}

		answers := []string{}

		for _, id := range []string{instance, unknownID} {
			method, address := target(route, id, 1, reservation)
			body := bodies[path.Base(route)]

			// A field that names the owner does nothing.
			got := s.must(client, method, address+"&id="+owner, body)
			if path.Base(route) == "output" {
				got = s.raw(client, address, "hello")
			}

			var problem struct{ Title, Detail string }

			decode(s.t, got, &problem)

			answers = append(answers, got.String()+" "+problem.Title+" "+problem.Detail)

			if !got.is(http.StatusNotFound, notFound) {
				s.t.Errorf("%s for %s: %s %s", route, id, got, got.body)
			}
		}

		if len(slices.Compact(slices.Clone(answers))) != 1 {
			s.t.Errorf("%s tells the two apart: %q", route, answers)
		}

		s.ownerInBody(client, route, owner, instance, bodies[path.Base(route)])
	}

	// A report can't name another worker.
	report := withField(s.t, reportOf(1, 9), "id", owner)

	got := s.must(client, http.MethodPost, reportRoute, report)
	if got.status != http.StatusBadRequest {
		s.t.Errorf("a report with another worker's ID: %s", got)
	}
}

// ownerInBody sends a body that names the instance's owner, which no route takes.
func (s *testServer) ownerInBody(
	client *http.Client, route, owner, instance string, body any,
) {
	s.t.Helper()

	if body == nil {
		return
	}

	method, address := target(route, instance, 1, 1)

	got := s.must(client, method, address, withField(s.t, body, "id", owner))
	if got.status != http.StatusBadRequest && got.status != http.StatusNotFound {
		s.t.Errorf("%s with the owner's ID in its body: %s", route, got)
	}
}

// raw sends the bytes of an output part.
func (s *testServer) raw(client *http.Client, address, data string) answer {
	s.t.Helper()

	request, err := http.NewRequestWithContext(
		s.t.Context(), http.MethodPost, s.address+address, strings.NewReader(data),
	)
	if err != nil || request == nil {
		s.t.Fatal(err)

		var none answer

		return none
	}

	request.Header.Set("Content-Type", "application/octet-stream")

	return s.do(client, request)
}

// Never: two programs of one worker that both get work.
func TestWorkerAPIOlderRunGetsNothing(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	member := server.joined("studio")
	// Two programs with one identity: the same certificate on connections of their
	// own.
	older, newer := member.held(), member.held()

	instance, reservation := server.reserved(older, 1, 1)

	got := server.must(newer, http.MethodPost, reportRoute, reportOf(2, 1))
	if got.status != http.StatusOK {
		t.Fatalf("the newer run: %s %s", got, got.body)
	}

	for name, sent := range map[string]answer{
		"report": server.must(older, http.MethodPost, reportRoute, reportOf(1, 2)),
		"claim": server.must(older, http.MethodPost, claimPath(instance),
			claimBody(1, reservation)),
	} {
		if !sent.is(http.StatusConflict, runSuperseded) {
			t.Errorf("a %s of the older run: %s", name, sent)
		}
	}

	checkWaitingReport(t, server, older, newer)
	checkClaimsAtOnce(t, server, older, newer, instance, reservation)
}

// checkWaitingReport has a report that waits for news end once a newer run reports.
func checkWaitingReport(t *testing.T, server *testServer, older, newer *http.Client) {
	t.Helper()

	// Nothing is new to this one, so it waits.
	first := server.must(older, http.MethodPost, reportRoute, reportOf(2, 2))

	var known worker.WorkerReportAnswer

	decode(t, first, &known)

	waiting := reportOf(2, 3)
	waiting.Control = known.Control
	ended := make(chan answer, 1)

	go func() {
		got, err := server.send(older, http.MethodPost, reportRoute, waiting)
		if err != nil {
			t.Error(err)
		}

		ended <- got
	}()

	time.Sleep(time.Second)

	next := reportOf(3, 1)
	next.Control = known.Control

	go func() { _, _ = server.send(newer, http.MethodPost, reportRoute, next) }()

	select {
	case got := <-ended:
		if !got.is(http.StatusConflict, runSuperseded) {
			t.Errorf("the waiting report of the older run: %s %s", got, got.body)
		}
	case <-time.After(8 * time.Second):
		t.Error("the waiting report of the older run didn't end")
	}
}

// checkClaimsAtOnce sends the claims of both runs at once, over and over.
func checkClaimsAtOnce(
	t *testing.T, server *testServer, older, newer *http.Client, instance string, reservation int,
) {
	t.Helper()

	const rounds = 10

	for round := range rounds {
		var (
			group    sync.WaitGroup
			old, now answer
		)

		group.Go(func() {
			old, _ = server.send(older, http.MethodPost, claimPath(instance),
				claimBody(2, reservation))
		})
		group.Go(func() {
			now, _ = server.send(newer, http.MethodPost, claimPath(instance),
				claimBody(3, reservation))
		})
		group.Wait()

		if !old.is(http.StatusConflict, runSuperseded) || now.status != http.StatusOK {
			t.Fatalf("round %d: the older run got %s, the newer %s %s", round, old, now, now.body)
		}
	}
}

// decode reads an answer's body.
func decode(t *testing.T, got answer, into any) {
	t.Helper()

	err := json.Unmarshal(got.body, into)
	if err != nil {
		t.Fatalf("%s: %v in %s", got, err, got.body)
	}
}

// withField is a message with one more field.
func withField(t *testing.T, message any, name string, value any) map[string]any {
	t.Helper()

	var fields map[string]any

	data, err := json.Marshal(message)
	if err == nil {
		err = json.Unmarshal(data, &fields)
	}

	if err != nil || fields == nil {
		t.Fatal("add a field: ", err)

		return nil
	}

	fields[name] = value

	return fields
}

// Never: a removed worker that goes on, also one whose report waits. An answer that
// waits also ends with the certificate.
func TestWorkerAPIWaitingAnswerEnds(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)

	// opened takes a first report, and returns what sends the next one, to which
	// nothing is new, so that it waits.
	opened := func(client *http.Client) func() <-chan answer {
		first := server.must(client, http.MethodPost, reportRoute, reportOf(1, 1))

		var known worker.WorkerReportAnswer

		decode(t, first, &known)

		report := reportOf(1, 2)
		report.Control = known.Control

		return func() <-chan answer {
			ended := make(chan answer, 1)

			go func() {
				got, err := server.send(client, http.MethodPost, reportRoute, report)
				if err != nil {
					t.Error(err)
				}

				ended <- got
			}()

			return ended
		}
	}
	wait := func(ended <-chan answer, within time.Duration, status int, code string) {
		t.Helper()

		select {
		case got := <-ended:
			if !got.is(status, code) {
				t.Errorf("the waiting report: %s %s, want %s", got, got.body, code)
			}
		case <-time.After(within):
			t.Errorf("the waiting report didn't end with %s", code)
		}
	}

	gone := server.joined("gone")
	ended := opened(gone.held())()

	time.Sleep(time.Second)
	server.remove(gone.id)
	wait(ended, 5*time.Second, http.StatusForbidden, workerRemoved)

	// The certificate ends three seconds from now, long before the report's hold.
	member := server.joined("studio")
	send := opened(member.held())
	server.clock.set(time.Until(member.certificate.Leaf.NotAfter) - 3*time.Second)
	wait(send(), 7*time.Second, http.StatusUnauthorized, invalidCertificate)
}
