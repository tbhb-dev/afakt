// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/api"
	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

var (
	_ StrictServerInterface = (*Handler)(nil)

	errIncomplete = errors.New("the workloads API needs the module of workloads, and a log")
)

// Workloads is what the module of workloads does for people and programs, in the
// server's project.
type Workloads interface {
	CreateWorkload(ctx context.Context, request workloads.CreateWorkloadRequest) (
		workloads.WorkloadRecord, error)
	ListWorkloads(ctx context.Context, after string, limit int) (workloads.WorkloadPage, error)
	GetWorkload(ctx context.Context, id string) (workloads.WorkloadRecord, error)
	GetStart(ctx context.Context, workloadID, startID string) (workloads.Start, error)
	StopStart(ctx context.Context, workloadID, startID string, grace time.Duration) error
	ReadOutput(ctx context.Context, query workloads.OutputQuery) (workloads.OutputSlice, error)
}

// Deps is what the handler calls.
type Deps struct {
	Workloads Workloads
	Log       *slog.Logger
}

// Handler serves the workloads API.
type Handler struct {
	workloads Workloads
	problems  problemdetails.Errors
	guard     func(http.Handler) http.Handler
}

// New returns the handler.
func New(deps Deps) (*Handler, error) {
	if deps.Workloads == nil || deps.Log == nil {
		return nil, errIncomplete
	}

	problems := problemdetails.Errors{Log: deps.Log}

	const schemas = "workloads/v1/schemas/"

	guard, err := apiwire.Guard(api.Schemas, map[string]apiwire.Route{
		"POST /api/v1/workloads": {
			Schema:  schemas + "WorkloadSpec.yaml",
			Limit:   0,
			Refusal: specRefusal,
		},
		"POST /api/v1/workloads/{id}/starts/{start}/stop": {
			Schema: schemas + "WorkloadStopRequest.yaml", Limit: 0, Refusal: nil,
		},
	}, problems)
	if err != nil {
		return nil, fmt.Errorf("set up the workloads API: %w", err)
	}

	return &Handler{workloads: deps.Workloads, problems: problems, guard: guard}, nil
}

func specRefusal(body []byte) error {
	var spec struct {
		Credentials []struct {
			Placeholder jsontext.Value `json:"placeholder"`
		} `json:"credentials"`
	}

	if json.Unmarshal(body, &spec) == nil {
		for i, credential := range spec.Credentials {
			if err := placeholderRefusal(i, credential.Placeholder); err != nil {
				return err
			}
		}
	}

	return unpinned(body)
}

// placeholderRefusal names fields rejected by the schema without quoting their values.
func placeholderRefusal(index int, raw jsontext.Value) error {
	if len(raw) == 0 {
		return nil
	}

	field := "credentials[" + strconv.Itoa(index) + "].placeholder"
	var placeholder map[string]jsontext.Value

	switch {
	case raw.Kind() != '{' || json.Unmarshal(raw, &placeholder) != nil:
		return invalidCredentialField(field, "must be an object")
	case placeholder["value"] != nil:
		return invalidCredentialField(field+".value", "is not supported")
	case placeholder["required"] != nil:
		return invalidCredentialField(field+".required", "is not supported")
	case string(placeholder["generate"]) != "true":
		return invalidCredentialField(field+".generate", "must be true")
	}

	var names []string
	if json.Unmarshal(placeholder["envNames"], &names) != nil ||
		len(names) == 0 || len(names) > workloads.MaxPlaceholderEnvNames {
		return invalidCredentialField(field+".envNames", "must contain one to four names")
	}

	seen := make(map[string]bool, len(names))
	for i, name := range names {
		if !workloads.ValidPlaceholderEnvName(name) || seen[name] {
			return invalidCredentialField(field+".envNames["+strconv.Itoa(i)+"]",
				"must be a valid, unique name that afakt does not use")
		}
		seen[name] = true
	}

	return nil
}

func invalidCredentialField(field, reason string) error {
	return problemdetails.New(http.StatusBadRequest, "InvalidRequest", "the credential is invalid",
		problemdetails.Field{Name: field, Detail: reason})
}

// RegisterHTTP adds the routes to mux. No route checks who calls, so the server
// of mux has to refuse every caller that may not have them.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	strict := NewStrictHandlerWithOptions(h, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  h.problems.Request,
		ResponseErrorHandlerFunc: h.problems.Response,
	})

	_ = HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseURL: "", BaseRouter: mux, Middlewares: []MiddlewareFunc{h.guard},
		ErrorHandlerFunc: h.problems.Request,
	})
}

// unpinned names the image without a digest in a spec that fails its schema,
// because a caller can correct that one.
func unpinned(body []byte) error {
	var spec struct {
		Containers []struct {
			Image string `json:"image"`
		} `json:"containers"`
	}

	// Whatever doesn't decode leaves the list short, and gets the usual answer.
	_ = json.Unmarshal(body, &spec)

	for i, container := range spec.Containers {
		_, pinned := workloads.ImageDigest(container.Image)
		if container.Image != "" && !pinned {
			return imageDigestRequired("containers[" + strconv.Itoa(i) + "].image")
		}
	}

	return nil
}

func imageDigestRequired(field string) error {
	return problemdetails.New(http.StatusBadRequest, "ImageDigestRequired",
		"the image reference needs a digest, such as @sha256:...",
		problemdetails.Field{Name: field, Detail: "has no digest"})
}
