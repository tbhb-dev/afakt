// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"sigs.k8s.io/yaml"

	server "go.tbhb.dev/afakt/internal/httpapi/workloads"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/common"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	workloadLocation = "/api/v1/workloads/01jzzzzzzzzzzzzzzzzzzzzzzz"
	workloadImage    = "example.test/job"
	testProfile      = "claude-code:subscription"
	testSecret       = "github-reader"
)

type workloadCreationServer struct {
	server.StrictServerInterface
}

func (workloadCreationServer) CreateWorkload(
	_ context.Context, request server.CreateWorkloadRequestObject,
) (server.CreateWorkloadResponseObject, error) {
	if request.Body == nil {
		return nil, errWrongRequest
	}

	spec := *request.Body
	if spec.LlmProfile != nil && *spec.LlmProfile != testProfile {
		return server.CreateWorkload404ApplicationProblemPlusJSONResponse(
			workloadProblem(http.StatusNotFound, "ProfileNotFound", "llmProfile"),
		), nil
	}

	if spec.Credentials != nil {
		seen := make(map[string]bool, len(*spec.Credentials))
		for index, entry := range *spec.Credentials {
			field := fmt.Sprintf("credentials[%d]", index)
			if seen[entry.Name] {
				return invalidWorkload("InvalidRequest", field+".name"), nil
			}

			seen[entry.Name] = true
			if entry.GithubPersonalAccessToken.SecretName != testSecret {
				return server.CreateWorkload404ApplicationProblemPlusJSONResponse(
					workloadProblem(http.StatusNotFound, "SecretNotFound", field+".githubPersonalAccessToken.secretName"),
				), nil
			}
		}
	}

	return server.CreateWorkload201JSONResponse{
		Body: workloads.Workload{
			Id: workloadID, FirstStartID: startID, Spec: spec, State: workloads.WorkloadStateWaiting,
			Name: nil, Reason: nil,
		},
		Headers: server.CreateWorkload201ResponseHeaders{Location: workloadLocation},
	}, nil
}

func (workloadCreationServer) GetWorkloadStart(
	_ context.Context, request server.GetWorkloadStartRequestObject,
) (server.GetWorkloadStartResponseObject, error) {
	if request.Id != workloadID || request.Start != startID {
		return nil, errWrongRequest
	}

	var answer server.GetWorkloadStart200JSONResponse

	answer.Id, answer.WorkloadID, answer.State = startID, workloadID, workloads.WorkloadStartStateWaiting
	answer.CreatedAt, answer.Command = "2026-12-30T14:00:00Z", []string{"/bin/echo", "hello world"}
	answer.Stdout, answer.Stderr = workloads.WorkloadOutputStateOpen, workloads.WorkloadOutputStateOpen

	return answer, nil
}

func workloadProblem(status int, code, field string) common.Error {
	return common.Error{
		Status: status, Code: code, Title: http.StatusText(status),
		Detail: "Check the workload spec.", TraceID: "0123456789abcdef0123456789abcdef",
		Errors: new([]common.FieldError{{Field: field, Detail: "Check this field."}}),
	}
}

func invalidWorkload(code, field string) server.CreateWorkload400ApplicationProblemPlusJSONResponse {
	return server.CreateWorkload400ApplicationProblemPlusJSONResponse{
		ProblemApplicationProblemPlusJSONResponse: server.ProblemApplicationProblemPlusJSONResponse(
			workloadProblem(http.StatusBadRequest, code, field),
		),
	}
}

// workloadSpecSchema resolves the source schema used by the generated create operation.
func workloadSpecSchema(t *testing.T) *jsonschema.Resolved {
	t.Helper()

	files := os.DirFS("../../../api/workloads/v1")
	loader := func(uri *url.URL) (*jsonschema.Schema, error) {
		source, err := fs.ReadFile(files, strings.TrimPrefix(uri.Path, "/"))
		if err != nil {
			return nil, fmt.Errorf("read workload schema: %w", err)
		}

		data, err := yaml.YAMLToJSON(source)
		if err != nil {
			return nil, fmt.Errorf("convert workload schema: %w", err)
		}

		var schema jsonschema.Schema
		if err := json.Unmarshal(data, &schema); err != nil {
			return nil, fmt.Errorf("decode workload schema: %w", err)
		}

		return &schema, nil
	}

	schema := jsonschema.Schema{Ref: "WorkloadSpec.yaml"}
	resolved, err := schema.Resolve(&jsonschema.ResolveOptions{
		BaseURI: "file:///schemas/create.json", Loader: loader, ValidateDefaults: false,
	})
	if err != nil {
		t.Fatal(err)
	}

	return resolved
}

// checkWorkloadSpec validates the raw JSON before the generated decoder discards unknown fields.
func checkWorkloadSpec(schema *jsonschema.Resolved) server.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/api/v1/workloads" {
				next.ServeHTTP(w, r)

				return
			}

			body, err := io.ReadAll(r.Body)
			if err != nil {
				_ = invalidWorkload("InvalidRequest", "body").VisitCreateWorkloadResponse(w)

				return
			}

			var spec any
			if err := json.Unmarshal(body, &spec); err != nil {
				_ = invalidWorkload("InvalidRequest", "body").VisitCreateWorkloadResponse(w)

				return
			}

			if err := schema.Validate(spec); err != nil {
				answer := workloadSchemaProblem(err, body)
				_ = answer.VisitCreateWorkloadResponse(w)

				return
			}

			r.Body = io.NopCloser(bytes.NewReader(body))
			next.ServeHTTP(w, r)
		})
	}
}

func workloadSchemaProblem(err error, body []byte) server.CreateWorkload400ApplicationProblemPlusJSONResponse {
	// Keep the test response independent of the validator's raw error text, which can contain values.
	switch message := err.Error(); {
	case strings.Contains(message, "validating /properties/image:"):
		var spec workloads.WorkloadSpec
		if json.Unmarshal(body, &spec) == nil && len(spec.Containers) == 1 &&
			!strings.Contains(spec.Containers[0].Image, "@") {
			return invalidWorkload("ImageDigestRequired", "containers[0].image")
		}

		return invalidWorkload("InvalidRequest", "containers[0].image")
	case strings.Contains(message, "validating /properties/vcpus:"):
		return invalidWorkload("InvalidRequest", "resources.vcpus")
	case strings.Contains(message, "validating /properties/credentials:"):
		return invalidWorkload("InvalidRequest", "credentials")
	default:
		return invalidWorkload("InvalidRequest", "body")
	}
}

func workloadCreationClient(t *testing.T) *workloads.ClientWithResponses {
	t.Helper()

	handler := server.HandlerWithOptions(
		server.NewStrictHandler(workloadCreationServer{StrictServerInterface: nil}, nil),
		server.StdHTTPServerOptions{Middlewares: []server.MiddlewareFunc{checkWorkloadSpec(workloadSpecSchema(t))}},
	)

	return newWorkloadsClient(t, handler)
}

func creationSpec() workloads.WorkloadSpec {
	return workloads.WorkloadSpec{
		Type: workloads.WorkloadSpecTypeJob, Resources: workloads.WorkloadResources{Vcpus: 1, Memory: "2GiB"},
		Containers: []workloads.WorkloadContainer{
			{Name: "job", Image: workloadImage + "@" + digest, Command: []string{"/bin/echo", "hello world"}},
		},
		LlmProfile: nil, Credentials: nil,
	}
}

func TestCreateWorkload(t *testing.T) {
	t.Parallel()

	client := workloadCreationClient(t)
	named := creationSpec()
	named.LlmProfile = new(testProfile)
	named.Credentials = new([]workloads.WorkloadCredential{{
		Name: "git", GithubPersonalAccessToken: workloads.GitHubPersonalAccessToken{SecretName: testSecret},
	}})

	empty := creationSpec()
	empty.Credentials = new([]workloads.WorkloadCredential{})
	empty.Containers[0].Command = []string{}

	for name, spec := range map[string]workloads.WorkloadSpec{
		"with named references": named, "without references": creationSpec(), "empty credentials and command": empty,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			created, err := client.CreateWorkloadWithResponse(t.Context(), spec)
			if err != nil || created.StatusCode() != http.StatusCreated || created.JSON201 == nil ||
				created.Headers201 == nil || created.Headers201.Location != workloadLocation {
				t.Fatalf("create workload: %v, %v", created, err)
			}

			workload := created.JSON201
			if workload.Id != workloadID || workload.FirstStartID != startID ||
				workload.State != workloads.WorkloadStateWaiting || !reflect.DeepEqual(workload.Spec, spec) {
				t.Fatalf("created workload: %+v", workload)
			}

			start, err := client.GetWorkloadStartWithResponse(t.Context(), workload.Id, workload.FirstStartID)
			if err != nil || start.JSON200 == nil || start.JSON200.Id != workload.FirstStartID ||
				start.JSON200.WorkloadID != workload.Id || start.JSON200.State != workloads.WorkloadStartStateWaiting {
				t.Fatalf("get first start: %v, %v", start, err)
			}
		})
	}
}

func TestCreateWorkloadRefusals(t *testing.T) {
	t.Parallel()

	client := workloadCreationClient(t)

	for name, test := range map[string]struct {
		body   string
		status int
		code   string
		field  string
	}{
		"invalid resources":    {body: "", status: 400, code: "InvalidRequest", field: "resources.vcpus"},
		"image without digest": {body: "", status: 400, code: "ImageDigestRequired", field: "containers[0].image"},
		"unknown profile":      {body: `,"llmProfile":"claude-code:missing"`, status: 404, code: "ProfileNotFound", field: "llmProfile"},
		"unknown secret": {
			body:   `,"credentials":[{"name":"git","githubPersonalAccessToken":{"secretName":"missing"}}]`,
			status: 404, code: "SecretNotFound", field: "credentials[0].githubPersonalAccessToken.secretName",
		},
		"duplicate name": {
			body: `,"credentials":[{"name":"git","githubPersonalAccessToken":{"secretName":"github-reader"}},` +
				`{"name":"git","githubPersonalAccessToken":{"secretName":"other"}}]`,
			status: 400, code: "InvalidRequest", field: "credentials[1].name",
		},
		"inline secret value": {
			body:   `,"credentials":[{"name":"git","githubPersonalAccessToken":{"secretName":"github-reader","value":"inline-secret"}}]`,
			status: 400, code: "InvalidRequest", field: "credentials",
		},
		"two kinds": {
			body:   `,"credentials":[{"name":"git","githubPersonalAccessToken":{"secretName":"github-reader"},"http":{}}]`,
			status: 400, code: "InvalidRequest", field: "credentials",
		},
		"no kind": {
			body: `,"credentials":[{"name":"git"}]`, status: 400, code: "InvalidRequest", field: "credentials",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			spec := creationSpec()
			switch name {
			case "invalid resources":
				spec.Resources.Vcpus = 0
			case "image without digest":
				spec.Containers[0].Image = workloadImage + ":latest"
			}

			body, err := json.Marshal(spec)
			if err != nil {
				t.Fatal(err)
			}

			_, err = client.CreateWorkloadWithBodyWithResponse(t.Context(), "application/json",
				strings.NewReader(string(body[:len(body)-1])+test.body+"}"))
			problem, ok := errors.AsType[*sdk.Error](err)
			if !ok || problem.Status != test.status || problem.Problem.Code != test.code ||
				problem.Problem.Errors == nil || len(*problem.Problem.Errors) != 1 ||
				(*problem.Problem.Errors)[0].Field != test.field {
				t.Fatalf("create workload refusal: %+v", err)
			}

			encoded, err := json.Marshal(problem.Problem)
			if err != nil {
				t.Fatal(err)
			}

			if bytes.Contains(encoded, []byte("inline-secret")) {
				t.Fatal("the problem echoed the inline secret value")
			}
		})
	}
}
