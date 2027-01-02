// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads_test

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	workloadapi "go.tbhb.dev/afakt/internal/httpapi/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// creator checks a workspace as the module does, and keeps the requests that it
// takes.
type creator struct {
	workloadapi.Workloads

	created chan workloads.CreateWorkloadRequest
}

func (c creator) CreateWorkload(
	_ context.Context, request workloads.CreateWorkloadRequest,
) (workloads.WorkloadRecord, string, error) {
	var record workloads.WorkloadRecord

	err := workloads.CheckWorkspace(request.Spec.Workspace)
	if err != nil {
		return record, "", err
	}

	spec, err := json.Marshal(request.Spec)
	if err != nil {
		return record, "", workloads.ErrInvalidWorkload
	}

	c.created <- request

	record.ID, record.FirstInstanceID = cursor, "workload_instance_01kc000000e008000000000002"
	record.Spec, record.State = workloads.StoredSpec(spec), workloads.WorkloadWaiting
	record.Workspace = workloads.WorkspaceStatus{
		Commit: strings.Repeat("a", 40), Branch: "agent/fix",
	}

	return record, "", nil
}

// The fields that the refusals name.
const (
	atGit        = "workspace.git"
	atRepository = atGit + ".repository"
	atRef        = atGit + ".ref"
	atBranch     = atGit + ".branch"
)

// create sends a spec with this workspace, and returns the answer.
func create(
	t *testing.T, workspace string,
) (*httptest.ResponseRecorder, chan workloads.CreateWorkloadRequest) {
	t.Helper()

	return createSpec(t, "", workspace)
}

func createSpec(
	t *testing.T, containerFields, specFields string,
) (*httptest.ResponseRecorder, chan workloads.CreateWorkloadRequest) {
	t.Helper()

	module := creator{Workloads: nil, created: make(chan workloads.CreateWorkloadRequest, 1)}

	handler, err := workloadapi.New(workloadapi.Deps{
		Log: slog.New(slog.DiscardHandler), Workloads: module,
	})
	if err != nil || handler == nil {
		t.Fatalf("make workload handler: %v", err)

		return httptest.NewRecorder(), module.created
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	body := `{"type":"Job","resources":{"vcpus":1,"memory":"2GiB"},"containers":[{"name":"main",` +
		`"image":"example.test/job@sha256:` + strings.Repeat("a", 64) + `","command":[]` +
		containerFields + `}]` + specFields + `}`
	request := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, "/api/v1/workloads", strings.NewReader(body),
	)
	request.Header.Set("Content-Type", "application/json")

	answer := httptest.NewRecorder()
	mux.ServeHTTP(answer, request)

	return answer, module.created
}

func TestCreateRefusesLiveInput(t *testing.T) {
	t.Parallel()

	for _, flag := range []string{`true`, `false`} {
		answer, created := createSpec(t, `,"stdin":`+flag, "")
		body := answer.Body.String()

		if answer.Code != http.StatusBadRequest ||
			!strings.Contains(body, `"field":"containers[0].stdin"`) || len(created) != 0 {
			t.Errorf(
				"stdin %s: status %d, body %s, created %d",
				flag,
				answer.Code,
				body,
				len(created),
			)
		}
	}
}

// Safety: a value that the server refuses names its field, whether the schema
// or the module finds it, and the answer never repeats the value.
func TestCreateRefusesWorkspace(t *testing.T) {
	t.Parallel()

	const secret, git = "hunter2", `,"workspace":{"git":{"repository":"https://example.test/a"`

	for name, row := range map[string]struct{ workspace, field string }{
		"a password in the address": {
			`,"workspace":{"git":{"repository":"https://me:hunter2@example.test/a"}}`,
			atRepository,
		},
		"not https": {
			`,"workspace":{"git":{"repository":"ssh://example.test/hunter2"}}`,
			atRepository,
		},
		"a short address": {
			`,"workspace":{"git":{"repository":"x"}}`, atRepository,
		},
		"no address":   {`,"workspace":{"git":{}}`, atRepository},
		"a long ref":   {git + `,"ref":"` + strings.Repeat("a", 256) + `"}}`, atRef},
		"an empty ref": {git + `,"ref":""}}`, atRef},
		"a number for a ref": {
			git + `,"ref":1}}`, atRef,
		},
		"a bad branch":      {git + `,"branch":"-x"}}`, atBranch},
		"no branch":         {git + `,"createBranch":true}}`, "workspace.git.createBranch"},
		"not a boolean":     {git + `,"createBranch":"yes"}}`, "workspace.git.createBranch"},
		"a secret field":    {git + `,"password":"hunter2"}}`, "workspace.git.password"},
		"an odd field":      {git + `,"hunter2 !":1}}`, atGit},
		"a folder":          {`,"workspace":{"folder":{"path":"/hunter2"}}`, "workspace.folder"},
		"no source":         {`,"workspace":{}`, atGit},
		"not an object":     {`,"workspace":"hunter2"`, "workspace"},
		"null":              {`,"workspace":null`, "workspace"},
		"git not an object": {`,"workspace":{"git":"hunter2"}`, atGit},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			answer, created := create(t, row.workspace)
			body := answer.Body.String()

			if answer.Code != http.StatusBadRequest ||
				!strings.Contains(body, `"field":"`+row.field+`"`) {
				t.Errorf("status %d, body %s, want the field %s", answer.Code, body, row.field)
			}

			if strings.Contains(body, secret) && !strings.Contains(row.field, secret) {
				t.Errorf("the answer repeats the value: %s", body)
			}

			if len(created) != 0 {
				t.Error("the workload was created")
			}
		})
	}
}

// The spec reaches the module as it was sent, and the answer shows it with what
// the workspace started with.
func TestCreateWithRepository(t *testing.T) {
	t.Parallel()

	sent := `,"workspace":{"git":{"repository":"https://example.test/widgets.git","ref":"v1",` +
		`"branch":"agent/fix","createBranch":true}}`
	answer, created := create(t, sent)

	if answer.Code != http.StatusCreated {
		t.Fatalf("status %d, body %s", answer.Code, answer.Body)
	}

	spec := (<-created).Spec
	want := workloads.JobGit{
		Repository: "https://example.test/widgets.git", Ref: "v1", Branch: "agent/fix",
		CreateBranch: true,
	}

	if spec.Workspace == nil || spec.Workspace.Git == nil || *spec.Workspace.Git != want {
		t.Errorf("the module got %+v", spec.Workspace)
	}

	body := answer.Body.String()
	for _, part := range []string{
		`"repository":"https://example.test/widgets.git"`, `"createBranch":true`,
		`"status":{"workspace":{"branch":"agent/fix","commit":"` + strings.Repeat("a", 40) + `"}}`,
	} {
		if !strings.Contains(body, part) {
			t.Errorf("the answer %s lacks %s", body, part)
		}
	}
}

// A spec without a workspace starts empty, and the module hears of none.
func TestCreateWithoutWorkspace(t *testing.T) {
	t.Parallel()

	answer, created := create(t, "")
	if answer.Code != http.StatusCreated {
		t.Fatalf("status %d, body %s", answer.Code, answer.Body)
	}

	if spec := (<-created).Spec; spec.Workspace != nil {
		t.Errorf("the module got %+v", spec.Workspace)
	}

	if strings.Contains(answer.Body.String(), `"workspace"`) &&
		!strings.Contains(answer.Body.String(), `"status"`) {
		t.Errorf("the answer invented a workspace: %s", answer.Body)
	}
}
