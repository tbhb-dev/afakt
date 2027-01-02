// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
	sdk "go.tbhb.dev/afakt/sdk/go/workload"
)

// GetInstanceCredentials gives the supervisor of an instance the credentials of its
// workload. It's the only place that takes a token of a credential out of its wrapper.
func (h *Handler) GetInstanceCredentials(
	ctx context.Context, request GetInstanceCredentialsRequestObject,
) (GetInstanceCredentialsResponseObject, error) {
	caller, _ := httpserver.CallerFrom(ctx)

	who, proven := caller.Detail.(instance)
	if !proven {
		return nil, errNotProven
	}

	// Any other ID gets the answer of an instance that doesn't exist.
	if request.Id != who.id {
		return nil, problemdetails.New(http.StatusNotFound, "NotFound", "no such instance")
	}

	credentials, err := h.api.Instances.Credentials(ctx, caller.ID, who.number)
	if err != nil {
		return nil, h.noCredentials(ctx, who.id, err)
	}

	return found(credentials), nil
}

// noCredentials says how to answer an error of the records, and logs the refusal. An
// answer about credentials names no secret and no reason, and only a failure of the
// database has a cause to log.
func (h *Handler) noCredentials(ctx context.Context, instanceID string, err error) error {
	var answer error

	switch {
	case errors.Is(err, workloads.ErrClaimRefused):
		answer = problemdetails.New(http.StatusConflict, "CredentialsNotAccepted",
			"the instance has a stop")
	case errors.Is(err, workloads.ErrInstanceNotCurrent):
		answer = notCurrent()
	case errors.Is(err, workloads.ErrCredentialsUnavailable):
		answer = problemdetails.New(http.StatusServiceUnavailable, "CredentialsUnavailable",
			"the server can't hand out the workload's credentials")
	default:
		return unavailable(err)
	}

	h.log.WarnContext(ctx, "refused a supervisor's request for credentials",
		"instance", instanceID, "answer", answer, "trace_id", telemetry.TraceID(ctx))

	return answer
}

// found is the answer with the credentials of an instance.
func found(credentials []workloads.Credential) GetInstanceCredentials200JSONResponse {
	list := make(sdk.CredentialList, 0, len(credentials))
	for _, credential := range credentials {
		entry := sdk.Credential{
			Name:        credential.Name,
			Kind:        credential.Kind,
			Token:       sdk.Token(credential.Token.Reveal()),
			Placeholder: nil,
		}
		if credential.Placeholder != nil {
			entry.Placeholder = &sdk.IssuedPlaceholder{
				EnvNames: credential.Placeholder.EnvNames, Value: credential.Placeholder.Value,
			}
		}

		list = append(list, entry)
	}

	return GetInstanceCredentials200JSONResponse{
		Body:    sdk.Credentials{Credentials: list},
		Headers: GetInstanceCredentials200ResponseHeaders{CacheControl: "no-store"},
	}
}

// String formats the server response without revealing any token.
func (r GetInstanceCredentials200JSONResponse) String() string {
	return fmt.Sprintf("{Body:%s Headers:%+v}", r.Body.String(), r.Headers)
}

// GoString formats the server response as Go syntax without revealing any token.
func (r GetInstanceCredentials200JSONResponse) GoString() string {
	return fmt.Sprintf(
		"workload.GetInstanceCredentials200JSONResponse{Body:%s, Headers:%#v}",
		r.Body.GoString(),
		r.Headers,
	)
}

// Format writes the server response without revealing any token for every format verb.
func (r GetInstanceCredentials200JSONResponse) Format(state fmt.State, verb rune) {
	if verb == 'v' && state.Flag('#') {
		_, _ = io.WriteString(state, r.GoString())

		return
	}

	_, _ = io.WriteString(state, r.String())
}

// LogValue returns a structured log value without any token.
func (r GetInstanceCredentials200JSONResponse) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Any("body", r.Body.LogValue()),
		slog.String("cacheControl", r.Headers.CacheControl),
	)
}
