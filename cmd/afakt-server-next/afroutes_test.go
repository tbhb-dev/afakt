// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	agentsapi "go.tbhb.dev/afakt/internal/httpapi/agents"
	workloadsapi "go.tbhb.dev/afakt/internal/httpapi/workloads"
)

type recordedRoutes struct {
	http.ServeMux

	patterns []string
}

func (r *recordedRoutes) HandleFunc(pattern string, _ func(http.ResponseWriter, *http.Request)) {
	r.patterns = append(r.patterns, pattern)
}

func TestAFWorkloadRouteReview(t *testing.T) {
	t.Parallel()

	routes := new(recordedRoutes)
	_ = agentsapi.HandlerWithOptions(nil, agentsapi.StdHTTPServerOptions{
		BaseRouter: routes, BaseURL: "", Middlewares: nil, ErrorHandlerFunc: nil,
	})
	_ = workloadsapi.HandlerWithOptions(nil, workloadsapi.StdHTTPServerOptions{
		BaseRouter: routes, BaseURL: "", Middlewares: nil, ErrorHandlerFunc: nil,
	})

	want := afWorkloadRoutes()
	slices.Sort(want)
	slices.Sort(routes.patterns)

	if !slices.Equal(routes.patterns, want) {
		t.Errorf(
			"agent and workload routes need an AF allowlist decision\ngenerated: %q\nallowed:   %q",
			routes.patterns,
			want,
		)
	}
}

func TestAFOnlyAllowedRoutes(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	server := newTestServer(t)
	server.start("--secrets-key-file="+server.key, afOriginFlag,
		afLoopbackFlag, afFreePortFlag)
	origin := "https://" + server.await(afAPIListener)
	bundle, certificate := server.loginAF(origin, newKey(t))
	client := server.client(bundle, certificate)

	for _, route := range afWorkloadRoutes() {
		method, path, _ := strings.Cut(route, " ")
		path = strings.NewReplacer("{id}", "none", "{instance}", "none", "{stream}", "Stdout").
			Replace(path)

		got := server.askAF(server.client(bundle, nil), method, origin+path, nil)
		if got.status != http.StatusUnauthorized {
			t.Errorf("%s %s without a certificate: %s", method, path, got)
		}

		got = server.askAF(client, method, origin+path, nil)
		if got.code == notFound || got.status == http.StatusUnauthorized {
			t.Errorf("allowed route %s %s: %s", method, path, got)
		}
	}

	for _, route := range deniedAFRoutes() {
		method, path, _ := strings.Cut(route, " ")

		got := server.askAF(client, method, origin+path, nil)
		if got.status != http.StatusNotFound {
			t.Errorf("disallowed route %s %s: %s", method, path, got)
		}
	}

	for _, route := range authRoutes() {
		got := server.askAF(client, route[0], origin+route[1], nil)
		if got.status != http.StatusNotFound {
			t.Errorf("disallowed route %s %s: %s", route[0], route[1], got)
		}
	}

	checkAFWorkloadAudit(t, server)
}

func deniedAFRoutes() []string {
	return []string{
		"GET /api/v1/admin/server",
		"POST /api/v1/admin/join",
		"GET /api/v1/models/llm-profiles",
		"POST /api/v1/models/llm-profiles",
		"GET /api/v1/models/llm-profiles/none",
		"PATCH /api/v1/models/llm-profiles/none",
		"DELETE /api/v1/models/llm-profiles/none",
		"GET /api/v1/secrets",
		"POST /api/v1/secrets",
		"GET /api/v1/secrets/none",
		"GET /api/v1/system/health",
		"GET /api/v1/system/status",
		"GET /api/v1/worker-tokens",
		"POST /api/v1/worker-tokens",
		"DELETE /api/v1/worker-tokens/none",
		"GET /api/v1/workers",
		"GET /api/v1/workers/none",
		"PATCH /api/v1/workers/none",
		"DELETE /api/v1/workers/none",
		"POST /api/v1/workers/none/cordon",
		"POST /api/v1/workers/none/uncordon",
		"GET /api/v1/workflows",
		"PUT /v1/workload-instances/none/patch",
	}
}

func checkAFWorkloadAudit(t *testing.T, server *testServer) {
	t.Helper()

	const query = `SELECT count(*) FROM audit_events
		WHERE action='af-api.request' AND proof='certificate' AND route='GET /api/v1/workloads'
		AND actor='operator' AND af_kind='superuser' AND computer_name='` + afTestComputer + `'
		AND af_sign_in_id='` + studioAF + `'`

	if got := server.count("audit", query); got != 1 {
		t.Errorf("workload list audit records with the verified sign-in: %d, want 1", got)
	}
}
