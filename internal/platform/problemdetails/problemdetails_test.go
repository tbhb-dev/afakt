// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package problemdetails_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"go.tbhb.dev/afakt/internal/platform/errs"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

const (
	schema   = "../../../api/server/v1/secret.json"
	secret   = "made-up-value-of-a-request"
	internal = "InternalError"
)

var (
	errQuoting = errors.New("unexpected " + secret)
	errDisk    = errors.New("disk on fire")
)

// errorSchema returns the Error of the server's API, with the FieldError that it names.
func errorSchema(t *testing.T) *jsonschema.Resolved {
	t.Helper()

	data, err := os.ReadFile(schema)
	if err != nil {
		t.Fatal(err)
	}

	var file, root jsonschema.Schema

	err = file.UnmarshalJSON(data)
	if err != nil {
		t.Fatal(err)
	}

	// The new API writes codes in CamelCase, as api/common/v1/schemas/Error.yaml says.
	errorDef, hasError := file.Defs["Error"]
	if !hasError || errorDef == nil {
		t.Fatalf("%s has no Error schema in $defs", schema)

		return nil
	}

	codeProp, hasCode := errorDef.Properties["code"]
	if !hasCode || codeProp == nil {
		t.Fatalf("%s has no code property in $defs.Error", schema)

		return nil
	}

	codeProp.Pattern = "^[A-Z][A-Za-z]*$"
	root.Ref, root.Defs = "#/$defs/Error", file.Defs

	resolved, err := root.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}

	return resolved
}

type answered struct {
	status            int
	contentType, body string
	code, detail, log string
}

// answer has one of the two handlers answer err, and checks the body against the schema.
func answer(
	t *testing.T, err error, pick func(problemdetails.Errors) func(http.ResponseWriter,
		*http.Request, error),
) answered {
	t.Helper()

	var logs bytes.Buffer

	handlers := problemdetails.Errors{Log: slog.New(slog.NewTextHandler(&logs, nil))}
	recorder := httptest.NewRecorder()
	recorder.Header().Set("Content-Length", "3") // As a handler that failed halfway can.
	pick(handlers)(recorder, httptest.NewRequestWithContext(context.Background(),
		http.MethodPost, "/", strings.NewReader(secret)), err)

	response := recorder.Result()

	body, readErr := io.ReadAll(response.Body)
	if readErr != nil {
		t.Fatal(readErr)
	}

	var instance map[string]any

	decodeErr := json.Unmarshal(body, &instance)
	if decodeErr != nil {
		t.Fatal(decodeErr, string(body))
	}

	invalid := errorSchema(t).Validate(instance)
	if invalid != nil {
		t.Errorf("%s doesn't fit the schema: %v", body, invalid)
	}

	code, _ := instance["code"].(string)
	detail, _ := instance["detail"].(string)
	trace, _ := instance["traceID"].(string)

	if instance["status"] != float64(response.StatusCode) ||
		instance["title"] != http.StatusText(response.StatusCode) ||
		response.Header.Get("Content-Length") != "" {
		t.Errorf("%d with %s", response.StatusCode, body)
	}

	if logs.Len() > 0 && !strings.Contains(logs.String(), "trace_id="+trace) {
		t.Errorf("the log lacks the trace ID %s: %s", trace, logs.String())
	}

	return answered{
		status: response.StatusCode, contentType: response.Header.Get("Content-Type"),
		body: string(body), code: code, detail: detail, log: logs.String(),
	}
}

func request(e problemdetails.Errors) func(http.ResponseWriter, *http.Request, error) {
	return e.Request
}

func response(e problemdetails.Errors) func(http.ResponseWriter, *http.Request, error) {
	return e.Response
}

// Safety: no answer about a request quotes it, and only a marked error reaches a person.
func TestAnswers(t *testing.T) {
	t.Parallel()

	quoting := fmt.Errorf("can't decode JSON body: %w", errQuoting)
	large := fmt.Errorf("can't decode JSON body: %w", &http.MaxBytesError{Limit: 1})
	missing := problemdetails.New(http.StatusNotFound, "ThingNotFound", "no such thing")
	broken := fmt.Errorf("%w: %w", problemdetails.New(http.StatusServiceUnavailable,
		"StoreUnavailable", "the store failed"), errDisk)

	for name, test := range map[string]struct {
		err          error
		from         func(problemdetails.Errors) func(http.ResponseWriter, *http.Request, error)
		status       int
		code, logged string
	}{
		"a body that doesn't decode": {quoting, request, 400, "InvalidRequest", ""},
		"a large body to decode":     {large, request, 413, "RequestTooLarge", ""},
		"a marked request error":     {missing, request, 404, "ThingNotFound", ""},
		"a marked error":             {fmt.Errorf("get: %w", missing), response, 404, "ThingNotFound", ""},
		"a marked failure":           {broken, response, 503, "StoreUnavailable", "disk on fire"},
		"a large body in a method":   {large, response, 413, "RequestTooLarge", ""},
		"an error that isn't marked": {quoting, response, 500, internal, secret},
		"a code without a status": {
			&errs.CodeError{Code: "SomeCode", Message: secret}, response, 500, internal, secret,
		},
		"a status that isn't a failure": {
			problemdetails.New(http.StatusOK, "fine", secret), response, 500, internal, secret,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := answer(t, test.err, test.from)

			if got.status != test.status || got.code != test.code ||
				got.contentType != problemdetails.ContentType {
				t.Errorf("got %d %s %s", got.status, got.contentType, got.body)
			}

			if strings.Contains(got.body, secret) || strings.Contains(got.body, "on fire") {
				t.Errorf("the answer quotes the error: %s", got.body)
			}

			if !strings.Contains(got.log, test.logged) || (test.logged == "") != (got.log == "") {
				t.Errorf("logged %q, want %q", got.log, test.logged)
			}
		})
	}
}

func TestFields(t *testing.T) {
	t.Parallel()

	problem := problemdetails.New(http.StatusUnprocessableEntity, "InvalidName", "not a name",
		problemdetails.Field{Name: "name", Detail: "not a name"})

	got := answer(t, problem, response)
	if !strings.Contains(got.body, `"errors":[{"field":"name","detail":"not a name"}]`) {
		t.Error(got.body)
	}

	coded, ok := errors.AsType[*errs.CodeError](error(problem))
	if !ok || coded.Code != "InvalidName" || problem.Error() != "InvalidName: not a name" {
		t.Error(problem)
	}
}
