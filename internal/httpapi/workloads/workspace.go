// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"maps"
	"net/http"
	"regexp"
	"slices"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	api "go.tbhb.dev/afakt/sdk/go/workloads"
)

// fieldName is a member's name that a problem can repeat. A name of another form
// could be anything that a caller has typed, also a password.
var fieldName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,31}$`)

// badField answers a value that the server refuses, with the name of its field
// and never with the value. It returns nil for another error.
func badField(err error) error {
	field, found := errors.AsType[*workloads.FieldError](err)
	if !found || field == nil {
		return nil
	}

	return problemdetails.New(http.StatusBadRequest, "InvalidRequest", field.Error(),
		problemdetails.Field{Name: field.Field, Detail: field.Detail})
}

// fieldFailure answers an error about one part of a spec, or returns nil.
func fieldFailure(err error) error {
	answer := badField(err)
	if answer != nil {
		return answer
	}

	return credentialFailure(err)
}

// badWorkspace names the field of a workspace in a body that fails its schema,
// because the schema's own answer doesn't. It returns nil if the workspace isn't
// what's wrong.
func badWorkspace(body []byte) error {
	var spec map[string]jsontext.Value

	// Whatever doesn't decode gets the usual answer.
	_ = json.Unmarshal(body, &spec)

	raw, found := spec["workspace"]
	if !found {
		return nil
	}

	workspace, err := members(raw, "workspace", map[string]jsontext.Kind{"git": '{'})
	if err != nil || workspace["git"] == nil {
		return answerField(err, workloads.CheckWorkspace(new(workloads.JobWorkspace)))
	}

	const text, truth = jsontext.Kind('"'), jsontext.Kind('t')

	git, err := members(workspace["git"], "workspace.git", map[string]jsontext.Kind{
		"repository": text, "ref": text, "branch": text, "createBranch": truth,
	})
	if err != nil {
		return answerField(err, nil)
	}

	for _, name := range []string{"ref", "branch"} {
		if string(git[name]) == `""` {
			return answerField(&workloads.FieldError{
				Field: "workspace.git." + name, Detail: "is empty",
			}, nil)
		}
	}

	var value workloads.JobGit

	// Every member has its type by now.
	_ = json.Unmarshal(workspace["git"], &value)

	return answerField(workloads.CheckWorkspace(&workloads.JobWorkspace{Git: &value}), nil)
}

// answerField is the answer to the first of two errors that names a field.
func answerField(first, second error) error {
	for _, err := range []error{first, second} {
		answer := badField(err)
		if answer != nil {
			return answer
		}
	}

	return nil
}

// members reads the members of the object at path, each of one of the kinds that
// known gives. A boolean's kind is 't' for both values.
func members(
	raw jsontext.Value, path string, known map[string]jsontext.Kind,
) (map[string]jsontext.Value, error) {
	var found map[string]jsontext.Value

	if raw.Kind() != '{' || json.Unmarshal(raw, &found) != nil {
		return nil, &workloads.FieldError{Field: path, Detail: "has to be an object"}
	}

	for _, name := range slices.Sorted(maps.Keys(found)) {
		kind := found[name].Kind()
		if kind == 'f' {
			kind = 't'
		}

		want, listed := known[name]

		switch {
		case !listed && fieldName.MatchString(name):
			return nil, &workloads.FieldError{Field: path + "." + name, Detail: "isn't a field"}
		case !listed:
			return nil, &workloads.FieldError{Field: path, Detail: "has a field that isn't one"}
		case kind != want:
			return nil, &workloads.FieldError{
				Field: path + "." + name, Detail: "has the wrong type",
			}
		}
	}

	return found, nil
}

// workspaceOf is the workspace of a spec of the API as the module has it.
func workspaceOf(spec *api.WorkloadWorkspace) *workloads.JobWorkspace {
	if spec == nil {
		return nil
	}

	git := &workloads.JobGit{
		Repository: spec.Git.Repository, Ref: "", Branch: "",
		CreateBranch: spec.Git.CreateBranch != nil && *spec.Git.CreateBranch,
	}
	if spec.Git.Ref != nil {
		git.Ref = *spec.Git.Ref
	}

	if spec.Git.Branch != nil {
		git.Branch = *spec.Git.Branch
	}

	return &workloads.JobWorkspace{Git: git}
}

// workspaceView is a stored workspace as the API shows it.
func workspaceView(workspace *workloads.JobWorkspace) *api.WorkloadWorkspace {
	if workspace == nil || workspace.Git == nil {
		return nil
	}

	git := workspace.Git
	view := &api.WorkloadWorkspace{Git: api.WorkloadWorkspaceGit{
		Repository: git.Repository, Ref: optional(git.Ref), Branch: optional(git.Branch),
		CreateBranch: nil,
	}}

	if git.CreateBranch {
		view.Git.CreateBranch = new(true)
	}

	return view
}

// statusView is what the server has learned about a workload, or nil.
func statusView(record workloads.WorkloadRecord) *api.WorkloadStatus {
	if record.Workspace.Commit == "" {
		return nil
	}

	return &api.WorkloadStatus{Workspace: &api.WorkloadWorkspaceStatus{
		Commit: record.Workspace.Commit, Branch: optional(record.Workspace.Branch),
	}}
}
