// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"testing"

	server "go.tbhb.dev/afakt/internal/httpapi/auth"
	"go.tbhb.dev/afakt/sdk/go/auth"
)

const (
	stamp         = "2027-01-01T12:05:00Z"
	signInToken   = "af_token_a"
	studiosSignIn = "6b5d8a1e-3b1f-5c1e-9b2a-0d4c3a2f1e00"
)

// signIns answers each operation of the group auth, and notes what it got.
type signIns struct{ got []string }

func (s *signIns) CreateAuthToken(
	context.Context, server.CreateAuthTokenRequestObject,
) (server.CreateAuthTokenResponseObject, error) {
	s.got = append(s.got, "create")

	return server.CreateAuthToken201JSONResponse{
		Id: signInToken, ExpiresAt: stamp, Token: "the-string",
	}, nil
}

func (s *signIns) ListAuthTokens(
	context.Context, server.ListAuthTokensRequestObject,
) (server.ListAuthTokensResponseObject, error) {
	s.got = append(s.got, "tokens")

	return server.ListAuthTokens200JSONResponse{Tokens: []auth.AuthToken{{
		Id: signInToken, ExpiresAt: stamp,
		UsedBy: &auth.AuthTokenUse{SessionID: studiosSignIn, Computer: name},
	}}}, nil
}

func (s *signIns) DeleteAuthToken(
	_ context.Context, request server.DeleteAuthTokenRequestObject,
) (server.DeleteAuthTokenResponseObject, error) {
	s.got = append(s.got, "delete token", request.Id)

	return server.DeleteAuthToken204Response{}, nil
}

func (s *signIns) ListAuthSessions(
	context.Context, server.ListAuthSessionsRequestObject,
) (server.ListAuthSessionsResponseObject, error) {
	s.got = append(s.got, "sessions")

	return server.ListAuthSessions200JSONResponse{Sessions: []auth.AuthSession{{
		Id: studiosSignIn, Computer: name, SignedInAt: stamp, CertificateExpiresAt: nil,
	}}}, nil
}

func (s *signIns) DeleteAuthSession(
	_ context.Context, request server.DeleteAuthSessionRequestObject,
) (server.DeleteAuthSessionResponseObject, error) {
	s.got = append(s.got, "delete session", request.Id)

	return server.DeleteAuthSession204Response{}, nil
}

func TestEachAuthOperation(t *testing.T) {
	t.Parallel()

	handlers, ctx := &signIns{got: nil}, t.Context()
	transport := serveUnix(t, server.HandlerFromMux(
		server.NewStrictHandler(handlers, nil), http.NewServeMux(),
	))

	client, err := auth.NewClientWithResponses(transport.URL(), auth.WithHTTPClient(transport))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	authReads(ctx, t, client)

	token, err := client.DeleteAuthTokenWithResponse(ctx, signInToken)
	if err != nil || token.StatusCode() != http.StatusNoContent {
		t.Fatalf("delete a token: %v", err)
	}

	session, err := client.DeleteAuthSessionWithResponse(ctx, studiosSignIn)
	if err != nil || session.StatusCode() != http.StatusNoContent {
		t.Fatalf("delete a session: %v", err)
	}

	want := []string{
		"create", "tokens", "sessions",
		"delete token", signInToken, "delete session", studiosSignIn,
	}
	if !slices.Equal(handlers.got, want) {
		t.Errorf("the server got %q", handlers.got)
	}
}

// authReads calls the operations that answer with a body.
func authReads(ctx context.Context, t *testing.T, client *auth.ClientWithResponses) {
	t.Helper()

	created, err := client.CreateAuthTokenWithResponse(ctx)
	if err != nil || created.JSON201.Token != "the-string" || created.JSON201.Id != signInToken {
		t.Fatalf("create: %v", err)
	}

	tokens, err := client.ListAuthTokensWithResponse(ctx)
	if err != nil || tokens.JSON200.Tokens[0].UsedBy.SessionID != studiosSignIn {
		t.Fatalf("tokens: %v", err)
	}

	sessions, err := client.ListAuthSessionsWithResponse(ctx)
	if err != nil || !reflect.DeepEqual(sessions.JSON200.Sessions, []auth.AuthSession{{
		Id: studiosSignIn, Computer: name, SignedInAt: stamp, CertificateExpiresAt: nil,
	}}) {
		t.Fatalf("sessions: %v", err)
	}
}
