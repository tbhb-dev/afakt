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
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"

	server "go.tbhb.dev/afakt/internal/httpapi/workloads"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/common"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	workloadLocation = "/api/v1/workloads/01jzzzzzzzzzzzzzzzzzzzzzzz"
	workloadImage    = "example.test/job"
	creationProfile  = "claude-code:subscription"
	unreadyProfile   = "claude-code:unready"
	githubReader     = "github-reader"
	registryReader   = "registry-reader" // A secret of another type.
	invalidRequest   = "InvalidRequest"
	noWorkerFits     = "NoWorkerFits"
	credentialField  = "credentials"

	largestWorkerMemoryGiB = 28
	workerOverheadMiB      = 512
)

type workloadCreationServer struct{}

func (s workloadCreationServer) answer(
	_ server.StrictHandlerFunc,
	_ string,
) server.StrictHandlerFunc {
	return func(_ context.Context, _ http.ResponseWriter, _ *http.Request, request any) (any, error) {
		switch request := request.(type) {
		case server.CreateWorkloadRequestObject:
			return s.createWorkload(request)
		case server.GetWorkloadInstanceRequestObject:
			return s.getWorkloadInstance(request)
		default:
			return nil, errWrongRequest
		}
	}
}

// checkContainers takes one container. No registry has this fixture's images, so
// only one with a digest works.
func checkContainers(containers []workloads.WorkloadContainer) any {
	if len(containers) != 1 {
		return invalidWorkload(invalidRequest, "containers")
	}

	if image := containers[0].Image; image == nil || !strings.Contains(*image, "@") {
		return server.CreateWorkload422ApplicationProblemPlusJSONResponse(workloadProblem(
			http.StatusUnprocessableEntity, "ImageNotResolved", "containers[0].image",
		))
	}

	return nil
}

func (workloadCreationServer) createWorkload(
	request server.CreateWorkloadRequestObject,
) (any, error) {
	if request.Body == nil {
		return nil, errWrongRequest
	}

	spec := *request.Body
	if spec.Resources.Vcpus < 1 {
		return invalidWorkload(invalidRequest, "resources.vcpus"), nil
	}

	refusal := checkContainers(spec.Containers)
	if refusal != nil {
		return refusal, nil
	}

	refusal = checkProfileName(spec.LlmProfile)
	if refusal != nil {
		return refusal, nil
	}

	if spec.Credentials != nil {
		refusal = checkCredentialNames(*spec.Credentials)
		if refusal != nil {
			return refusal, nil
		}
	}

	// The fixture sends guest memory in whole GiB. The registered worker is busy.
	guestGiB, err := strconv.ParseUint(strings.TrimSuffix(spec.Resources.Memory, "GiB"), 10, 32)
	if err != nil {
		return nil, fmt.Errorf("read fixture memory: %w", err)
	}

	const mibPerGiB = 1024
	if guestGiB*mibPerGiB+workerOverheadMiB > largestWorkerMemoryGiB*mibPerGiB {
		return workerMemoryProblem(guestGiB), nil
	}

	return server.CreateWorkload201JSONResponse{
		Body: workloads.Workload{
			Id:              workloadID,
			FirstInstanceID: instanceID,
			Spec:            spec,
			Status:          workloads.WorkloadStatus{Images: []workloads.WorkloadImage{}},
			State:           workloads.WorkloadStateWaiting,
			Name:            nil,
			Reason:          nil,
		},
		Headers: server.CreateWorkload201ResponseHeaders{Location: workloadLocation},
	}, nil
}

func workerMemoryProblem(
	guestGiB uint64,
) server.CreateWorkload422ApplicationProblemPlusJSONResponse {
	problem := workloadProblem(http.StatusUnprocessableEntity, noWorkerFits, "resources.memory")
	problem.Detail = fmt.Sprintf(
		"The workload needs %d GiB of memory plus %d MiB of worker overhead. "+
			"The largest registered worker offers %d GiB.",
		guestGiB, workerOverheadMiB, largestWorkerMemoryGiB,
	)

	return server.CreateWorkload422ApplicationProblemPlusJSONResponse(problem)
}

func checkProfileName(profile *string) any {
	switch {
	case profile == nil || *profile == creationProfile:
		return nil
	case *profile == unreadyProfile:
		return server.CreateWorkload422ApplicationProblemPlusJSONResponse(
			workloadProblem(http.StatusUnprocessableEntity, "ProfileNotReady", "llmProfile"),
		)
	default:
		return server.CreateWorkload404ApplicationProblemPlusJSONResponse(
			workloadProblem(http.StatusNotFound, "ProfileNotFound", "llmProfile"),
		)
	}
}

func checkCredentialNames(credentials []workloads.WorkloadCredential) any {
	seen := make(map[string]bool, len(credentials))
	for index, entry := range credentials {
		field := fmt.Sprintf("credentials[%d]", index)
		if seen[entry.Name] {
			return invalidWorkload(invalidRequest, field+".name")
		}

		seen[entry.Name] = true

		secretName := entry.GithubPersonalAccessToken.SecretName
		if secretName == "" {
			return invalidWorkload(invalidRequest, field+".githubPersonalAccessToken")
		}

		if secretName == registryReader {
			return invalidWorkload(
				"SecretTypeMismatch",
				field+".githubPersonalAccessToken.secretName",
			)
		}

		if secretName != githubReader {
			return server.CreateWorkload404ApplicationProblemPlusJSONResponse(
				workloadProblem(
					http.StatusNotFound,
					"SecretNotFound",
					field+".githubPersonalAccessToken.secretName",
				),
			)
		}
	}

	return nil
}

func (workloadCreationServer) getWorkloadInstance(
	request server.GetWorkloadInstanceRequestObject,
) (any, error) {
	if request.Id != workloadID || request.Instance != instanceID {
		return nil, errWrongRequest
	}

	var answer server.GetWorkloadInstance200JSONResponse

	answer.Id, answer.WorkloadID, answer.State = instanceID, workloadID, workloads.WorkloadInstanceStateWaiting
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

func invalidWorkload(
	code, field string,
) server.CreateWorkload400ApplicationProblemPlusJSONResponse {
	return server.CreateWorkload400ApplicationProblemPlusJSONResponse{
		ProblemApplicationProblemPlusJSONResponse: server.ProblemApplicationProblemPlusJSONResponse(
			workloadProblem(http.StatusBadRequest, code, field),
		),
	}
}

// checkCredentialFields checks the closed credential objects before the generated decoder
// discards unknown fields.
func checkCredentialFields(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/api/v1/workloads" {
			next.ServeHTTP(writer, request)

			return
		}

		body, err := io.ReadAll(request.Body)
		if err != nil {
			_ = invalidWorkload(invalidRequest, "body").VisitCreateWorkloadResponse(writer)

			return
		}

		var spec struct {
			Credentials json.RawMessage `json:"credentials"`
		}

		err = json.Unmarshal(body, &spec)
		if err != nil {
			_ = invalidWorkload(invalidRequest, "body").VisitCreateWorkloadResponse(writer)

			return
		}

		if len(spec.Credentials) > 0 {
			decoder := json.NewDecoder(bytes.NewReader(spec.Credentials))
			decoder.DisallowUnknownFields()

			var credentials []workloads.WorkloadCredential

			err = decoder.Decode(&credentials)
			if err != nil {
				_ = invalidWorkload(
					invalidRequest,
					credentialField,
				).VisitCreateWorkloadResponse(writer)

				return
			}
		}

		request.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(writer, request)
	})
}

func workloadCreationClient(t *testing.T) *workloads.ClientWithResponses {
	t.Helper()

	handler := server.HandlerFromMux(
		server.NewStrictHandler(
			nil,
			[]server.StrictMiddlewareFunc{workloadCreationServer{}.answer},
		),
		http.NewServeMux(),
	)

	return newWorkloadsClient(t, checkCredentialFields(handler))
}

func creationSpec() workloads.WorkloadSpec {
	return workloads.WorkloadSpec{
		Type:      workloads.WorkloadSpecTypeJob,
		Resources: workloads.WorkloadResources{Vcpus: 1, Memory: "2GiB"},
		Containers: []workloads.WorkloadContainer{
			{
				Name:    "job",
				Image:   new(workloadImage + "@" + digest),
				Command: []string{"/bin/echo", "hello world"},

				StdinContent: nil,
			},
		},
		LlmProfile:   nil,
		Credentials:  nil,
		AllowPrivate: nil,
	}
}

func TestCreateWorkload(t *testing.T) {
	t.Parallel()

	client := workloadCreationClient(t)
	named := creationSpec()
	named.LlmProfile = new(creationProfile)
	named.Credentials = new([]workloads.WorkloadCredential{
		{
			Name: "git",
			GithubPersonalAccessToken: workloads.GitHubPersonalAccessToken{
				SecretName: githubReader,
			},
		},
	})

	empty := creationSpec()
	empty.Credentials = new([]workloads.WorkloadCredential{})
	empty.Containers[0].Command = []string{}

	for name, spec := range map[string]workloads.WorkloadSpec{
		"with named references": named, "without references": creationSpec(), "empty credentials and command": empty,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkCreatedWorkload(t, client, spec)
		})
	}
}

func checkCreatedWorkload(
	t *testing.T,
	client *workloads.ClientWithResponses,
	spec workloads.WorkloadSpec,
) {
	t.Helper()

	created, err := client.CreateWorkloadWithResponse(t.Context(), spec)
	if err != nil || created.StatusCode() != http.StatusCreated || created.JSON201 == nil ||
		created.Headers201 == nil || created.Headers201.Location != workloadLocation {
		t.Fatalf("create workload: %v, %v", created, err)

		return
	}

	workload := created.JSON201
	if workload.Id != workloadID || workload.FirstInstanceID != instanceID ||
		workload.State != workloads.WorkloadStateWaiting || !reflect.DeepEqual(workload.Spec, spec) {
		t.Fatalf("created workload: %+v", workload)
	}

	checkFirstInstance(t, client, workload)
}

func checkFirstInstance(
	t *testing.T,
	client *workloads.ClientWithResponses,
	workload *workloads.Workload,
) {
	t.Helper()

	instance, err := client.GetWorkloadInstanceWithResponse(
		t.Context(),
		workload.Id,
		workload.FirstInstanceID,
	)
	if err != nil || instance.JSON200 == nil || instance.JSON200.Id != workload.FirstInstanceID ||
		instance.JSON200.WorkloadID != workload.Id || instance.JSON200.State != workloads.WorkloadInstanceStateWaiting {
		t.Fatalf("get first instance: %v, %v", instance, err)
	}
}

func TestCreateWorkloadRefusals(t *testing.T) {
	t.Parallel()

	client := workloadCreationClient(t)

	for name, test := range map[string]workloadRefusal{
		"invalid resources": {body: "", status: 400, code: invalidRequest, field: "resources.vcpus"},
		"unresolved image":  {body: "", status: 422, code: "ImageNotResolved", field: "containers[0].image"},
		"unknown profile": {
			body: `,"llmProfile":"claude-code:missing"`, status: 404, code: "ProfileNotFound", field: "llmProfile",
		},
		"unknown secret": {
			body:   `,"credentials":[{"name":"git","githubPersonalAccessToken":{"secretName":"missing"}}]`,
			status: 404, code: "SecretNotFound", field: "credentials[0].githubPersonalAccessToken.secretName",
		},
		"unready profile": {
			body: `,"llmProfile":"claude-code:unready"`, status: 422, code: "ProfileNotReady", field: "llmProfile",
		},
		"secret of another type": {
			body:   `,"credentials":[{"name":"git","githubPersonalAccessToken":{"secretName":"registry-reader"}}]`,
			status: 400, code: "SecretTypeMismatch", field: "credentials[0].githubPersonalAccessToken.secretName",
		},
		"duplicate name": {
			body: `,"credentials":[{"name":"git","githubPersonalAccessToken":{"secretName":"github-reader"}},` +
				`{"name":"git","githubPersonalAccessToken":{"secretName":"other"}}]`,
			status: 400, code: invalidRequest, field: "credentials[1].name",
		},
		"inline secret value": {
			body: `,"credentials":[{"name":"git","githubPersonalAccessToken":` +
				`{"secretName":"github-reader","value":"inline-secret"}}]`,
			status: 400, code: invalidRequest, field: credentialField,
		},
		"two kinds": {
			body:   `,"credentials":[{"name":"git","githubPersonalAccessToken":{"secretName":"github-reader"},"http":{}}]`,
			status: 400, code: invalidRequest, field: credentialField,
		},
		"no kind": {
			body: `,"credentials":[{"name":"git"}]`, status: 400, code: invalidRequest,
			field: "credentials[0].githubPersonalAccessToken",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkWorkloadRefusal(t, client, name, test)
		})
	}

	t.Run("worker memory limit", func(t *testing.T) {
		t.Parallel()

		checkWorkloadMemoryLimit(t, client)
	})
}

func checkWorkloadMemoryLimit(t *testing.T, client *workloads.ClientWithResponses) {
	t.Helper()

	spec := creationSpec()
	spec.Resources.Memory = "32GiB"

	_, err := client.CreateWorkloadWithResponse(t.Context(), spec)

	problem, ok := errors.AsType[*sdk.Error](err)
	if !ok || problem.Status != http.StatusUnprocessableEntity ||
		problem.Problem.Code != noWorkerFits {
		t.Fatalf("create workload refusal: %+v", err)

		return
	}

	if !strings.Contains(problem.Problem.Detail, "needs 32 GiB") ||
		!strings.Contains(problem.Problem.Detail, "offers 28 GiB") {
		t.Fatalf("memory refusal detail: %q", problem.Problem.Detail)
	}

	spec.Resources.Memory = "24GiB"
	checkCreatedWorkload(t, client, spec)
}

type workloadRefusal struct {
	body   string
	status int
	code   string
	field  string
}

func checkWorkloadRefusal(
	t *testing.T,
	client *workloads.ClientWithResponses,
	name string,
	test workloadRefusal,
) {
	t.Helper()

	body := refusedWorkloadBody(t, name, test.body)
	_, err := client.CreateWorkloadWithBodyWithResponse(t.Context(), "application/json", body)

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
}

func refusedWorkloadBody(t *testing.T, name, extraFields string) *strings.Reader {
	t.Helper()

	spec := creationSpec()

	switch name {
	case "invalid resources":
		spec.Resources.Vcpus = 0
	case "unresolved image":
		spec.Containers[0].Image = new(workloadImage + ":latest")
	}

	body, err := json.Marshal(spec)
	if err != nil {
		panic(err) // The fixture contains only JSON-serializable fields.
	}

	return strings.NewReader(string(body[:len(body)-1]) + extraFields + "}")
}
