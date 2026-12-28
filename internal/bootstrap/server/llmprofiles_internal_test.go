// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	app "go.tbhb.dev/afakt/internal/app/ownership"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/idbytes"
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
	unix    func(target, tag, sent string) (int, string, string)
}

func startProfileRoutes(t *testing.T, hold app.Hold) *profileRoutes {
	t.Helper()

	store, _, err := sqlite.Folder{State: "", Log: nil}.Open(t.Context())
	requireOK(t, err)
	t.Cleanup(func() { _ = store.Close() })

	routes, addresses := new(profileRoutes), make(chan string, 2)
	routes.values = secretstoretest.NewFake(0)
	log := slog.New(listenerLog{slog.NewTextHandler(&routes.logs, nil), addresses})

	t.Cleanup(func() { // After the server has stopped.
		if strings.Contains(routes.answers.String()+routes.logs.String(), routeValue) {
			t.Errorf("the value left the server: %s %s", &routes.answers, &routes.logs)
		}
	})

	// Only a server with a lock can create secrets.
	locked := secrets.New(store, routes.values, store, &fakeLock{nil}, log, deploymentOf(t, store))
	routes.ids = createSecrets(t, locked, "first", "second")

	service, err := secrets.Start(t.Context(), log, store, hold.Lock, hold.Sole, routes.values)
	requireOK(t, err)

	socket := filepath.Join(socketFolder(t), "s")
	routes.tcp = serveSecrets(
		t, log, addresses, socket, service, llmprofiles.New(store, store, service),
	)
	routes.unix = taggedCaller(t, unixNetwork, socket)

	for _, name := range []string{"first", "second"} {
		<-time.After(2 * time.Millisecond) // IDs sort by the millisecond.

		sent := newProfile(name, routes.ids[name])
		routes.expect(t, "POST"+profilesPath, sent, http.StatusCreated, notLoaded)
	}

	return routes
}

// expect sends a request over the socket, and wants these parts of the answer in order.
func (r *profileRoutes) expect(t *testing.T, target, sent string, status int, want ...string) {
	t.Helper()
	r.expectTagged(t, target, "", sent, status, want...)
}

// expectTagged is expect with a tag for If-Match, and returns the tag of the answer.
func (r *profileRoutes) expectTagged(
	t *testing.T, target, tag, sent string, status int, want ...string,
) string {
	t.Helper()

	got, newTag, body := r.unix(target, tag, sent)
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

	return newTag
}

func pointTo(secretID string) string {
	return `[{"op":"replace","path":"/secret_id","value":"` + secretID + `"}]`
}

func newProfile(name, secretID string) string {
	return `{"provider":"claude-code","name":"` + name + `","secret_id":"` + secretID + `"}`
}

func TestLLMProfileRoutes(t *testing.T) {
	t.Parallel()

	routes := startProfileRoutes(t, soleHold(&fakeLock{nil}))
	routes.expect(t, firstRoute, "", http.StatusOK, isReady)

	routes.values.Fail(secret.ErrSecretStoreLocked)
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
}

// Somebody replaces a secret that the provider refuses, while the server runs.
func TestLLMProfileChange(t *testing.T) {
	t.Parallel()

	const (
		patch  = "PATCH" + profilesPath + "/claude-code:first"
		remove = "DELETE" + profilesPath + "/claude-code:first"
		stale  = "revision-mismatch"
	)

	routes := startProfileRoutes(t, soleHold(&fakeLock{nil}))
	first, second := routes.ids["first"], routes.ids["second"]
	old := routes.expectTagged(t, firstRoute, "", "", http.StatusOK, isReady)

	next := routes.expectTagged(t, patch, old, pointTo(second), http.StatusOK,
		`"revision":2`, `"secret_name":"second"`, notLoaded)
	if next != strings.Replace(old, `:1"`, `:2"`, 1) {
		t.Errorf("the tag %s became %s", old, next)
	}

	routes.expect(t, firstRoute, "", http.StatusOK, `"secret_name":"second"`, isReady)
	routes.expectTagged(t, patch, old, pointTo(first), http.StatusPreconditionFailed, stale)
	routes.expectTagged(t, remove, next, "", http.StatusNoContent)
	routes.expect(t, firstRoute, "", http.StatusNotFound, "profile-not-found")

	// Another profile takes the name, at the revision of the old tag.
	routes.expect(t, "POST"+profilesPath, newProfile("first", first), http.StatusCreated)
	routes.expectTagged(t, patch, old, pointTo(second), http.StatusPreconditionFailed, stale)
	routes.expectTagged(t, remove, old, "", http.StatusPreconditionFailed, stale)
	routes.expect(t, firstRoute, "", http.StatusOK,
		`"revision":1`, `"secret_name":"first"`, isReady)
}

// heldProfile is what a name stands for. Without a tag, no profile has the name.
type heldProfile struct{ tag, secretID string }

// status is what the server has to answer to a change with this tag.
func (h heldProfile) status(method, tag string) int {
	switch {
	case method == http.MethodPost && h.tag == "":
		return http.StatusCreated
	case method == http.MethodPost:
		return http.StatusConflict
	case tag == "":
		return http.StatusPreconditionRequired
	case h.tag == "":
		return http.StatusNotFound
	case tag != h.tag:
		return http.StatusPreconditionFailed
	case method == http.MethodPatch:
		return http.StatusOK
	default:
		return http.StatusNoContent
	}
}

// profileModel is what the server has to know after the changes so far.
type profileModel struct {
	routes *profileRoutes
	names  []string
	held   map[string]heldProfile // By name.
	tags   []string               // Every tag so far, and one that no profile ever had.
}

// change sends a random change, often with a tag that's out of date.
func (m *profileModel) change(run *rapid.T) {
	name := rapid.SampledFrom(m.names).Draw(run, "name")
	method := rapid.SampledFrom([]string{
		http.MethodPost, http.MethodPatch, http.MethodDelete,
	}).Draw(run, "method")

	now := m.held[name]
	secretID := m.routes.ids[rapid.SampledFrom([]string{"first", "second"}).Draw(run, "secret")]

	// The last tag is often the current one.
	tag := rapid.SampledFrom(append(m.tags, m.tags[len(m.tags)-1], now.tag)).Draw(run, "tag")
	path, sent := profilesPath+"/claude-code:"+name, pointTo(secretID)

	if method == http.MethodPost {
		path, sent = profilesPath, newProfile(name, secretID)
	}

	want := now.status(method, tag)
	status, answered, body := m.routes.unix(method+path, tag, sent)
	m.routes.answers.WriteString(body)

	if status != want || answered != "" && slices.Contains(m.tags, answered) {
		run.Fatalf("%s %s with %s at %s: got %d %s %s, want %d and a new tag",
			method, name, tag, now.tag, status, answered, body, want)
	}

	switch status {
	case http.StatusCreated, http.StatusOK:
		m.held[name], m.tags = heldProfile{answered, secretID}, append(m.tags, answered)
	case http.StatusNoContent:
		delete(m.held, name)
	}
}

// Whatever happened before, only the tag of a profile as it is now can change or delete
// it. Any other request leaves every profile as it is.
func TestLLMProfileTags(t *testing.T) {
	t.Parallel()

	routes := startProfileRoutes(t, soleHold(&fakeLock{nil}))
	runs := 0

	rapid.Check(t, func(run *rapid.T) {
		runs++ // Each run has its own names, because they share the server.
		names := []string{fmt.Sprintf("a%d", runs), fmt.Sprintf("b%d", runs)}
		model := profileModel{routes, names, map[string]heldProfile{}, []string{
			`"` + llmprofile.NewID(time.Now(), idbytes.New()) + `:1"`,
		}}

		for range rapid.IntRange(1, 12).Draw(run, "steps") {
			model.change(run)

			for _, name := range names {
				want := model.held[name]

				_, tag, body := routes.unix(listRoute+"/claude-code:"+name, "", "")
				if tag != want.tag || !strings.Contains(body, want.secretID) {
					run.Fatalf("%s is %s %s, want %+v", name, tag, body, want)
				}
			}
		}
	})
}

// Behind a pooler, people can still manage the names.
func TestLLMProfileRoutesWithoutLock(t *testing.T) {
	t.Parallel()

	routes := startProfileRoutes(t, app.Hold{Lock: app.Unavailable{}, Path: "", Sole: false})
	routes.expect(t, firstRoute, "", http.StatusOK, noStore+`unavailable"`)
	routes.expect(t, listRoute, "", http.StatusOK, notLoaded, notLoaded)
}

// A list never loads a secret, so only the gateway's own load can make it say ready.
func TestGatewaySharesProfiles(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	state, values := stateFolder(t), secretstoretest.NewFake(0)
	createProfile(t, state, values)

	next, upstream := standIn(t)
	send, stop := startSignIns(t, &logs, state, values, nil, upstream)
	_, before := send(listRoute, "")

	finish(t, next, supervisor(t, filepath.Join(state, "link.sock"))(http.StatusOK, "one "))

	_, after := send(listRoute, "")

	requireOK(t, stop())

	if !strings.Contains(before, notLoaded) || !strings.Contains(after, isReady) {
		t.Errorf("before a model request: %s, after it: %s", before, after)
	}
}
