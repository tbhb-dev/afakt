// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	profilesPath = " /api/v1/llm-profiles"
	listRoute    = "GET" + profilesPath
	firstRoute   = listRoute + "/claude-code:first"
	secondRoute  = listRoute + "/claude-code:second"
	notLoaded    = `"state":"not-loaded"`
	isReady      = `"state":"ready"`
	noStore      = `"state":"unavailable","state_reason":"secret-store-`
)

// profileRoutes is a server with the secrets first and second, and a profile for each.
type profileRoutes struct {
	values  *secretstoretest.Fake
	logs    bytes.Buffer
	answers strings.Builder
	ids     map[string]string // Of the secrets.
	tcp     string
	unix    func(target, sent string) (int, string)
}

func startProfileRoutes(t *testing.T, lock port.ServerLock) *profileRoutes {
	t.Helper()

	store, err := openStore(t.Context(), "")
	requireOK(t, err)
	t.Cleanup(func() { _ = store.Close() })

	routes, addresses := new(profileRoutes), make(chan string, 2)
	routes.values = secretstoretest.NewFake(0)
	log := slog.New(listenerLog{slog.NewTextHandler(&routes.logs, nil), addresses})

	// Only a server with a lock can create secrets.
	locked := secrets.New(store, routes.values, store, &fakeLock{nil}, log, deploymentOf(t, store))
	routes.ids = createSecrets(t, locked, "first", "second")

	service, err := startSecrets(t.Context(), log, store, lock, routes.values)
	requireOK(t, err)

	socket := filepath.Join(socketFolder(t), "s")
	routes.tcp = serveSecrets(
		t, log, addresses, socket, service, llmprofiles.New(store, store, service),
	)
	routes.unix = caller(t, unixNetwork, socket)

	for _, name := range []string{"first", "second"} {
		<-time.After(2 * time.Millisecond) // IDs sort by the millisecond.

		sent := `{"provider":"claude-code","name":"` + name + `","secret_id":"` + routes.ids[name] + `"}`
		routes.expect(t, "POST"+profilesPath, sent, http.StatusCreated, notLoaded)
	}

	return routes
}

// expect sends a request over the socket, and wants these parts of the answer in order.
func (r *profileRoutes) expect(t *testing.T, target, sent string, status int, want ...string) {
	t.Helper()

	got, body := r.unix(target, sent)
	r.answers.WriteString(body)

	rest, found := body, true
	for _, part := range want {
		if _, rest, found = strings.Cut(rest, part); !found {
			break
		}
	}

	if got != status || !found {
		t.Errorf("%s: got %d %s, want %d with %q", target, got, body, status, want)
	}
}

func TestLLMProfileRoutes(t *testing.T) {
	t.Parallel()

	routes := startProfileRoutes(t, &fakeLock{nil})
	routes.expect(t, firstRoute, "", http.StatusOK, isReady)

	routes.values.Fail(port.ErrSecretStoreLocked)
	routes.expect(t, firstRoute, "", http.StatusOK, isReady)
	routes.expect(t, secondRoute, "", http.StatusOK, noStore+`locked"`)

	routes.expect(t, listRoute, "", http.StatusOK,
		`"name":"second"`, notLoaded, `"name":"first"`, isReady)
	routes.expect(t, listRoute+"?secret_id="+routes.ids["first"], "", http.StatusOK,
		`{"profiles":[{`, `"name":"first"`, isReady, `}]}`)

	overTCP := caller(t, "tcp", routes.tcp)
	for _, target := range []string{"POST" + profilesPath, listRoute, firstRoute} {
		status, body := overTCP(target, "")
		if status != http.StatusForbidden || !strings.Contains(body, "not-allowed") {
			t.Errorf("%s over TCP: got %d %s", target, status, body)
		}
	}

	if strings.Contains(routes.answers.String()+routes.logs.String(), routeValue) {
		t.Errorf("the value left the server: %s %s", &routes.answers, &routes.logs)
	}
}

// Behind a pooler, people can still manage the names.
func TestLLMProfileRoutesWithoutLock(t *testing.T) {
	t.Parallel()

	routes := startProfileRoutes(t, noLock{memoryLock{}})
	routes.expect(t, firstRoute, "", http.StatusOK, noStore+`unavailable"`)
	routes.expect(t, listRoute, "", http.StatusOK, notLoaded, notLoaded)
}

// A list never loads a secret, so only the gateway's own load can make it say ready.
func TestGatewaySharesProfiles(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	state, values := stateFolder(t), secretstoretest.NewFake(0)
	createProfile(t, state, values)

	next, dial, roots := standIn(t)
	send, stop := startSignIns(t, &logs, state, values, nil, dial, roots)
	_, before := send(listRoute, "")

	finish(t, next, supervisor(t, filepath.Join(state, "link.sock"))(http.StatusOK, "one "))

	_, after := send(listRoute, "")

	requireOK(t, stop())

	if !strings.Contains(before, notLoaded) || !strings.Contains(after, isReady) {
		t.Errorf("before a model request: %s, after it: %s", before, after)
	}
}
