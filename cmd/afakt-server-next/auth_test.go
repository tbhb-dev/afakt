// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The routes for af's sign-in tokens and sign-ins in a running server.

package main

import (
	"context"
	"crypto"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	auditserver "go.tbhb.dev/afakt/internal/modules/audit/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/audit/audittest"
	"go.tbhb.dev/afakt/internal/modules/identity"
	identityserver "go.tbhb.dev/afakt/internal/modules/identity/afaktserver"
	secretsserver "go.tbhb.dev/afakt/internal/modules/secrets/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadsserver "go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/auth"
)

const (
	afGrants   = "/api/v1/auth/tokens"
	afSessions = "/api/v1/auth/sessions"
	studioAF   = "6b5d8a1e-3b1f-5c1e-9b2a-0d4c3a2f1e00"
)

// authRoutes are the five routes, each with an ID that nothing has.
func authRoutes() [][2]string {
	return [][2]string{
		{http.MethodPost, afGrants},
		{http.MethodGet, afGrants},
		{http.MethodDelete, afGrants + "/none"},
		{http.MethodGet, afSessions},
		{http.MethodDelete, afSessions + "/none"},
	}
}

func routed(t *testing.T, mux *http.ServeMux, method, path string) bool {
	t.Helper()

	request := httptest.NewRequestWithContext(t.Context(), method, path, http.NoBody)
	_, pattern := mux.Handler(request)

	return pattern != ""
}

// The routes are on the mux of the server's own socket, and on no other one.
func TestAFRoutesAreOnlyOnTheSocket(t *testing.T) {
	t.Parallel()

	server := newTestServer(t)
	muxes := map[string]*http.ServeMux{}
	server.fixtures = func(_ *secretsserver.Module, deps moduleDeps) {
		muxes["socket"], muxes["link"] = deps.apiMux, deps.linkMux
	}
	server.start(append(server.workerAPIArgs(), afOriginFlag, afLoopbackFlag, afFreePortFlag)...)

	if len(server.remote) != 2 {
		t.Fatalf("%d muxes of the worker API and the workload API", len(server.remote))
	}

	muxes["worker"], muxes["workload"] = server.remote[0], server.remote[1]
	health := "http://" + server.await("health")

	for _, route := range authRoutes() {
		for name, mux := range muxes {
			if routed(t, mux, route[0], route[1]) != (name == "socket") {
				t.Errorf("%s %s on the mux %s: %t", route[0], route[1], name, name != "socket")
			}
		}

		request, err := http.NewRequestWithContext(t.Context(), route[0], health+route[1], nil)
		if err != nil {
			t.Fatal(err)
		}

		if got := server.do(new(http.Client), request); got.status < http.StatusBadRequest {
			t.Errorf("%s %s over TCP: %s", route[0], route[1], got)
		}
	}
}

// authClient is the generated client on the server's socket.
func (s *testServer) authClient() *auth.ClientWithResponses {
	s.t.Helper()

	transport, err := sdk.New(workloadSocket(filepath.Join(s.dir, apiSocketFile)))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	client, err := auth.NewClientWithResponses(transport.URL(), auth.WithHTTPClient(transport))
	if err != nil {
		panic(err)
	}

	return client
}

// newAFToken creates a sign-in token, reads its string, and notes the string's parts as
// secrets.
func (s *testServer) newAFToken() (string, string, joinstring.JoinString) {
	s.t.Helper()

	var read joinstring.JoinString

	created, err := s.authClient().CreateAuthTokenWithResponse(s.t.Context())
	if err != nil || created.JSON201 == nil {
		s.t.Fatal("create a sign-in token:", err)

		return "", "", read
	}

	text := created.JSON201.Token

	read, err = joinstring.Parse(identity.AFJoinPrefix, text)
	if err != nil {
		s.t.Fatal(err)
	}

	// The token's payload and signature, and a part of the string's middle.
	parts := strings.Split(read.JoinToken.Reveal(), ".")
	s.secrets = append(s.secrets, identity.AFJoinPrefix, parts[1], parts[2], text[100:160])

	return created.JSON201.Id, text, read
}

// checkAFToken checks a string's token with the keys of the server's authority.
func (s *testServer) checkAFToken(tokenID string, read joinstring.JoinString) {
	s.t.Helper()

	domain, err := spiffe.ParseTrustDomain(read.TrustDomain)
	if err != nil {
		s.t.Fatal(err)
	}

	_, err = spiffe.ParseBundle(domain, read.TrustBundle)
	if err != nil {
		s.t.Error("the bundle of the string:", err)
	}

	keys, err := s.issuer.TokenKeys(s.t.Context())
	if err != nil {
		s.t.Fatal(err)
	}

	checked, err := spiffe.CheckAFToken(
		spiffe.NewSecret("Bearer "+read.JoinToken.Reveal()), domain,
		func(keyID string) (crypto.PublicKey, bool) {
			key, found := keys[keyID]

			return key, found
		},
	)
	if err != nil || checked.Subject.Part() != tokenID {
		s.t.Errorf("CheckAFToken() = %v, %v, want the token %s", checked.Subject, err, tokenID)
	}
}

type heldLock struct{}

func (heldLock) Held(context.Context) error { return nil }

func (heldLock) Release() error { return nil }

// signInWith uses a token as the login of af does, through a module of identity on the
// server's database. It returns what checks a request with the certificate.
func (s *testServer) signInWith(tokenID string) func() error {
	s.t.Helper()

	module, err := identityserver.New(identityserver.Deps{
		Config: identity.DefaultConfig(), DB: s.db.For("identity"),
		DeploymentID: s.db.DeploymentID, Keys: s.keys,
		Hold: ownership.Hold{Lock: heldLock{}, Path: "", Sole: true},
		Log:  slog.New(slog.DiscardHandler),
	})
	if err != nil || module == nil {
		s.t.Fatal(err)

		return nil // For the nil analyzer.
	}

	err = module.Start(s.t.Context())
	if err != nil {
		s.t.Fatal(err)
	}

	var (
		signIns     = module.SignIns(new(audittest.Logger))
		login       identity.AFLogin
		certificate *x509.Certificate
	)

	login.TokenID, login.AFID, login.Computer = tokenID, studioAF, "studio"
	login.Address, login.Request = "192.0.2.1", secretBytes(s.request(newKey(s.t)))

	certificate, _, err = signIns.Login(s.t.Context(), login)
	if err != nil {
		s.t.Fatal(err)
	}

	return func() error {
		_, err := signIns.CheckRequest(s.t.Context(), studioAF, certificate)

		return err
	}
}

// says checks the status of an answer, and that its body has each part.
func (s *testServer) says(method, path string, status int, parts ...string) {
	s.t.Helper()

	got := s.admin(method, path)
	if got.status != status || !containsAll(string(got.body), parts) {
		s.t.Errorf("%s %s: got %s %s, want %d with %q", method, path, got, got.body, status, parts)
	}
}

// A token signs af in once: the operator creates it, sees who used it, and ends the
// sign-in. Each change has a record of who made it, and no record, answer or log line
// has the string.
func TestAFSignInToken(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	server := newTestServer(t)
	server.start(append(server.workerAPIArgs(), afOriginFlag, afLoopbackFlag, afFreePortFlag)...)

	tokenID, text, read := server.newAFToken()
	server.checkAFToken(tokenID, read)

	// The string names the af API, not the worker API, and joins no worker.
	_, err := joinstring.Parse(workloads.WorkerJoinPrefix, text)
	if read.Address != afOrigin || !errors.Is(err, joinstring.ErrInvalid) {
		t.Errorf("the string names %s, and a worker reads it: %v", read.Address, err)
	}

	server.says(http.MethodGet, afGrants, http.StatusOK, `"id":"`+tokenID+`"`, `"expiresAt":"`)

	checkRequest := server.signInWith(tokenID)

	server.says(http.MethodGet, afGrants, http.StatusOK,
		`"usedBy":{"computer":"studio","sessionID":"`+studioAF+`"}`)
	server.says(http.MethodGet, afSessions, http.StatusOK, `"id":"`+studioAF+`"`,
		`"computer":"studio"`, `"signedInAt":"`, `"certificateExpiresAt":"`)
	server.says(http.MethodDelete, afGrants+"/"+tokenID, http.StatusConflict,
		`"TokenUsed"`, "`afakt auth delete ID`")

	err = checkRequest()
	if err != nil {
		t.Fatal("before the deletion:", err)
	}

	server.says(http.MethodDelete, afSessions+"/"+studioAF, http.StatusNoContent)
	server.says(http.MethodDelete, afSessions+"/"+studioAF, http.StatusNotFound)

	err = checkRequest()
	if !errors.Is(err, identity.ErrAFNotSignedIn) {
		t.Error("after the deletion:", err)
	}

	unused, _, _ := server.newAFToken()
	server.says(http.MethodDelete, afGrants+"/"+unused, http.StatusNoContent)
	server.says(http.MethodDelete, afGrants+"/"+unused, http.StatusNotFound, `"NotFound"`)
	// An ID of another form, here the string itself, is quoted nowhere.
	server.says(http.MethodDelete, afGrants+"/"+text, http.StatusNotFound, `"NotFound"`)
	server.says(http.MethodDelete, afSessions+"/"+text, http.StatusNotFound, `"NotFound"`)

	server.checkAFRecords()
	checkNoSecrets(t, server)
	server.stop()
	server.checkAFFiles()
}

func (s *testServer) checkAFRecords() {
	s.t.Helper()

	for action, want := range map[string]int{
		"auth-tokens.create": 2, "auth-tokens.delete": 1, "auth.delete": 1,
	} {
		records := s.recordsOf(action)
		if len(records) != want {
			s.t.Errorf("%d records of %s, want %d", len(records), action, want)
		}

		for _, one := range records {
			if one.actor != ownActor(s.t) {
				s.t.Errorf("a record of %s by %q", action, one.actor)
			}
		}
	}
}

// checkAFFiles searches every file of a stopped server, so each column of each table,
// for the parts of the strings.
func (s *testServer) checkAFFiles() {
	s.t.Helper()

	var kept strings.Builder

	data := os.DirFS(s.dir)

	err := fs.WalkDir(data, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}

		content, err := fs.ReadFile(data, path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}

		kept.Write(content)

		return nil
	})
	if err != nil || !strings.Contains(kept.String(), "auth-tokens.create") {
		s.t.Fatal("the search of the server's files found no record:", err)
	}

	for _, secret := range s.secrets {
		if strings.Contains(kept.String(), secret) {
			s.t.Errorf("a file of the server has %q", secret)
		}
	}
}

// The address of the af API alone starts the authority, and no worker API.
func TestAFOriginAloneStartsTheAuthority(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	server := newTestServer(t)
	server.start("--secrets-key-file="+server.key, afOriginFlag, afLoopbackFlag, afFreePortFlag)
	server.await(afAPIListener)

	_, _, read := server.newAFToken()
	if read.Address != afOrigin {
		t.Error("the string names", read.Address)
	}

	server.says(http.MethodPost, grantsPath, http.StatusConflict, "WorkerAPIOriginNotSet")

	if log := server.log.String(); strings.Contains(log, workerAPIListener) {
		t.Errorf("the log has a worker API: %s", log)
	}
}

// Without the address, only the creation of a token is refused.
func TestAFRoutesWithoutAnOrigin(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	server := newTestServer(t)
	server.start()

	server.says(http.MethodPost, afGrants, http.StatusConflict,
		`"AFAPIOriginNotSet"`, "server.af_api_origin")
	server.says(http.MethodGet, afGrants, http.StatusOK, `{"tokens":[]}`)
	server.says(http.MethodGet, afSessions, http.StatusOK, `{"sessions":[]}`)
	server.says(http.MethodDelete, afGrants+"/af_token_01kc000000e008000000000001",
		http.StatusNotFound)
	server.says(http.MethodDelete, afSessions+"/"+studioAF, http.StatusNotFound)
}

// Without the lock on its database, a server has no route of the sign-ins, and one that
// has an address for af doesn't start.
func TestAFRoutesWithoutTheLock(t *testing.T) {
	t.Parallel()

	for origin, want := range map[string]error{"": nil, afOrigin: errNoAFLock} {
		var deps moduleDeps

		deps.apiMux, deps.server.AFAPIOrigin = http.NewServeMux(), origin

		// The server stops before it calls any module.
		err := registerWorkerAPI(deps, nil, new(workloadsserver.Module), nil,
			new(auditserver.Module), nil, new(moduleHooks))
		if !errors.Is(err, want) {
			t.Errorf("with %q: %v", origin, err)
		}

		for _, route := range authRoutes() {
			if routed(t, deps.apiMux, route[0], route[1]) {
				t.Errorf("with %q: %s %s", origin, route[0], route[1])
			}
		}
	}
}
