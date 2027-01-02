// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/agentheader"
)

const (
	plainSession = "plain"
	codexHarness = "codex"
)

// A connection can carry concurrent requests, including ones with no claims. A
// detached continuation of one request keeps that request's claims and caller.
func TestAgentClaimsStayWithTheRequest(t *testing.T) {
	t.Parallel()

	const count = 16

	var arrived, detached, requests sync.WaitGroup

	arrived.Add(count)
	detached.Add(count)

	remotes := make(chan string, count)
	mux := requestClaimMux(t, &arrived, &detached, remotes)

	server := New(slog.New(slog.DiscardHandler), mux, Options{
		AgentSource: agentheader.Guest,
		Caller:      func(*http.Request) (Caller, error) { return Caller{ID: "workload"}, nil },
	})
	served := httptest.NewUnstartedServer(http.HandlerFunc(server.serve))
	served.EnableHTTP2 = true
	served.StartTLS()
	t.Cleanup(served.Close)

	for index := range count {
		requests.Go(func() {
			session := fmt.Sprintf("s%d", index)
			if index%2 == 0 {
				session = plainSession
			}

			requestClaim(t, served, session)
		})
	}

	requests.Wait()
	close(remotes)
	detached.Wait()

	var address string

	for remote := range remotes {
		if address != "" && address != remote {
			t.Errorf("requests used different connections")
		}

		address = remote
	}
}

func requestClaimMux(
	t *testing.T,
	arrived, detached *sync.WaitGroup,
	remotes chan<- string,
) *http.ServeMux {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{session}", func(writer http.ResponseWriter, request *http.Request) {
		session := request.PathValue("session")

		arrived.Done()
		arrived.Wait()

		remotes <- request.RemoteAddr

		go func(ctx context.Context) {
			defer detached.Done()

			<-ctx.Done()
			checkRequestClaim(context.WithoutCancel(ctx), t, session)
		}(request.Context())

		checkRequestClaim(request.Context(), t, session)
		writer.WriteHeader(http.StatusNoContent)
	})

	return mux
}

func requestClaim(t *testing.T, served *httptest.Server, session string) {
	t.Helper()

	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		served.URL+"/"+session,
		http.NoBody,
	)
	request.RequestURI = ""

	if session != plainSession {
		request.Header.Set(
			agentheader.Name,
			"harness=codex;session="+session+";source=client;actor=impostor",
		)
	}

	response, err := served.Client().Do(request)
	if err != nil {
		t.Error(err)

		return
	}

	defer func() { _ = response.Body.Close() }()

	if response.ProtoMajor != 2 || response.StatusCode != http.StatusNoContent {
		t.Errorf("the response is %s %s", response.Proto, response.Status)
	}

	_, _ = io.Copy(io.Discard, response.Body)
}

func checkRequestClaim(ctx context.Context, t *testing.T, session string) {
	t.Helper()

	claims, source := agentheader.FromContext(ctx)
	caller, _ := CallerFrom(ctx)

	if caller.ID != "workload" {
		t.Errorf("caller is %q", caller.ID)
	}

	if session == plainSession {
		if claims != (agentheader.Claims{}) || source != "" {
			t.Errorf("plain request got %+v from %q", claims, source)
		}

		return
	}

	if claims.Session != session || claims.Harness != codexHarness || source != agentheader.Guest {
		t.Errorf("request %q got %+v from %q", session, claims, source)
	}
}
