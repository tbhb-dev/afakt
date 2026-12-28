// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"maps"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"go.tbhb.dev/afakt/internal/domain/llmprofile"
)

// The files that the build generates from api/server/v1.
const generated = "../../../../api/server/v1/gen/"

// operation is what the test reads of an operation in gen/openapi.json.
type operation struct {
	OperationID string `json:"operationId"`
	Responses   map[string]struct {
		Content map[string]struct {
			Schema struct {
				Ref string `json:"$ref"`
			} `json:"schema"`
		} `json:"content"`
	} `json:"responses"`
}

// types returns the type of each answer, under its status and content type.
func (o operation) types() map[string]string {
	types := map[string]string{}

	for status, answer := range o.Responses {
		for media, body := range answer.Content {
			types[status+" "+media] = strings.TrimPrefix(body.Schema.Ref, "#/components/schemas/")
		}
	}

	return types
}

// asked is a request for one operation, and the state of the server that it meets. Without a status, any success does.
type asked struct {
	query              string
	stranger, stopping bool
	fails              error // Of the service.
	status             int
}

// otherAnswers has the requests that get each operation's other answers.
func otherAnswers() map[string][]asked {
	return map[string][]asked{
		"listLLMProfiles": {
			{query: "?secret_id=x", status: http.StatusBadRequest},
			{stranger: true, status: http.StatusForbidden},
			{fails: errors.ErrUnsupported, status: http.StatusInternalServerError},
			{fails: context.Canceled, status: http.StatusServiceUnavailable},
			{stopping: true, status: http.StatusServiceUnavailable},
			{fails: context.DeadlineExceeded, status: http.StatusGatewayTimeout},
		},
	}
}

// listing has one profile with every field, and fails with err.
type listing struct {
	LLMProfileService

	err error
}

func (l listing) List(context.Context, string, string) ([]llmprofile.View, error) {
	var view llmprofile.View

	view.State, view.Reason = llmprofile.StateReady, llmprofile.ReasonSecretRefused
	view.Record.SecretName = "work"
	view.Record.Profile.ID = "llm_profile_01kc000000e008000000000001"
	view.Record.Profile.SecretID = "secret_01kc000000e008000000000001"
	view.Record.Profile.Ref = llmprofile.Ref{Provider: llmprofile.ClaudeCode, Name: "primary"}
	view.Record.Profile.Revision = 1

	return []llmprofile.View{view}, l.err
}

// answer sends a request to the server's handler, as its own user on its socket does, unless the caller is a stranger.
func answer(t *testing.T, method, route string, ask asked) *httptest.ResponseRecorder {
	t.Helper()

	server := new(Server)
	server.Profiles = listing{nil, ask.fails}
	server.Requests, server.Checks, server.Webhook = new(Requests), Checks{}, http.NotFoundHandler()

	handler, err := server.routes(t.Context(), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)

		return httptest.NewRecorder()
	}

	if ask.stopping {
		server.Requests.Drain(func() {})
	}

	uid := os.Geteuid()
	if ask.stranger {
		uid++
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(
		context.WithValue(t.Context(), callerKey{}, uid), strings.ToUpper(method), route+ask.query, nil))

	return recorder
}

// decode reads one generated file.
func decode(t *testing.T, file string, value any) {
	t.Helper()

	data, err := os.ReadFile(generated + file)
	if err == nil {
		err = json.Unmarshal(data, value)
	}

	if err != nil {
		t.Fatal(err)
	}
}

// matches checks a body against the type of this name in the folder's published schema. A plain text is a string.
func matches(t *testing.T, name, media, body string) error {
	t.Helper()

	var (
		published jsonschema.Schema
		instance  any
	)

	decode(t, "schema.json", &published)
	published.Ref = "#/$defs/" + name

	resolved, err := published.Resolve(nil)

	switch {
	case media == "text/plain":
		instance = body
	case err == nil:
		err = json.Unmarshal([]byte(body), &instance)
	}

	if err != nil {
		return err //nolint:wrapcheck // The test prints it.
	}

	return resolved.Validate(instance) //nolint:wrapcheck // As above.
}

// Each operation of the contract goes to the server's handler. Every answer needs a status that the contract lists,
// and a body of the type that it gives for that status and content type. Each listed answer has to come once.
func TestContract(t *testing.T) {
	t.Parallel()

	var contract struct {
		Paths map[string]map[string]operation `json:"paths"`
	}

	decode(t, "openapi.json", &contract)

	if len(contract.Paths) == 0 {
		t.Fatal("the contract has no paths")
	}

	for route, methods := range contract.Paths {
		for method, operation := range methods {
			types, got := operation.types(), map[string]bool{}

			for _, ask := range append([]asked{{}}, otherAnswers()[operation.OperationID]...) {
				recorder := answer(t, method, route, ask)
				media, _, _ := mime.ParseMediaType(recorder.Header().Get("Content-Type"))
				kind := strconv.Itoa(recorder.Code) + " " + media
				got[kind] = true

				if ask.status == 0 && recorder.Code/100 != 2 || ask.status != 0 && ask.status != recorder.Code ||
					types[kind] == "" {
					t.Errorf("%s %s%s: got %s %q, want status %d (0 is a success) in the contract",
						method, route, ask.query, kind, recorder.Body, ask.status)
				} else if err := matches(t, types[kind], media, recorder.Body.String()); err != nil {
					t.Errorf("%s %s%s: %s isn't a %s: %v", method, route, ask.query, recorder.Body, types[kind], err)
				}
			}

			for _, kind := range slices.Sorted(maps.Keys(types)) {
				if !got[kind] {
					t.Errorf("%s %s: no request got the answer %s of the contract", method, route, kind)
				}
			}
		}
	}
}
