// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	maxRequest     = 64 << 10 // For a new secret, this has the value in base64.
	maxSecretValue = 32 << 10
	dryRunQuery    = "dry_run=true"
	// A vendor's check takes up to 2 minutes, and the answer needs time after it.
	newSecretLimit  = 3 * time.Minute
	newSecretAnswer = newSecretLimit + 15*time.Second
)

var (
	errInvalidRequest  = errors.New(badRequest)
	errRequestTooLarge = errors.New("request-too-large")

	_ error = (*http.MaxBytesError)(nil) // Tells errortype how net/http uses it.
)

// SecretCreator checks and stores new secrets. secrets.Creator implements it.
type SecretCreator interface {
	Create(ctx context.Context, request secrets.NewSecret) (secret.Secret, error)
	Prepare(ctx context.Context, record secret.Secret, skipTool bool) (tool string, err error)
}

// RegisterNewSecret adds the route that creates a secret in the project, for the same
// callers as RegisterSecrets. The end of ctx cancels the open requests. With
// ?dry_run=true, the route only says whether the server could create the secret.
func RegisterNewSecret(
	ctx context.Context, mux *http.ServeMux, log *slog.Logger, creator SecretCreator,
	project string, uid int,
) error {
	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		return fmt.Errorf("register new secret: %w", err)
	}

	secretRoutes(mux, log, uid)("POST /api/v1/secrets", func(
		writer http.ResponseWriter, request *http.Request,
	) (int, any, error) {
		asked, err := readNewSecret(checker, writer, request)
		if err != nil {
			return 0, nil, err
		}

		asked.Actor, asked.Record.ProjectID = "uid:"+strconv.Itoa(uid), project

		// ServeListener's limit is for short requests. The one for reading ends with the body.
		err = http.NewResponseController(writer).SetWriteDeadline(time.Now().Add(newSecretAnswer))
		if err != nil {
			return 0, nil, fmt.Errorf("extend request: %w", err)
		}

		use, cancel := context.WithTimeout(request.Context(), newSecretLimit)
		defer cancel()
		defer context.AfterFunc(ctx, cancel)()

		if request.URL.RawQuery == dryRunQuery {
			//nolint:contextcheck // As below.
			tool, err := creator.Prepare(use, asked.Record, asked.SkipCheck)

			//nolint:wrapcheck // No answer holds an error's text.
			return http.StatusOK, serverv1.NewSecretDryRun{Tool: tool}, err
		}

		//nolint:contextcheck // The request's context, which ctx also ends.
		record, err := creator.Create(use, asked)
		if err != nil {
			return 0, nil, err //nolint:wrapcheck // No answer holds an error's text.
		}

		writer.Header().Set("Location", "/api/v1/secrets/"+record.ID)

		return http.StatusCreated, secretBody(record), nil
	})

	return nil
}

// readBody reads the body of a request that takes no query, or only this one. Any other
// could be a mistyped dry run, which must not create something.
func readBody(writer http.ResponseWriter, request *http.Request, query string) ([]byte, error) {
	raw, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, maxRequest))
	if _, large := errors.AsType[*http.MaxBytesError](err); large {
		return nil, errRequestTooLarge
	}

	if err != nil || request.URL.RawQuery != "" && request.URL.RawQuery != query {
		return nil, errInvalidRequest
	}

	return raw, nil
}

// readNewSecret returns errors that hold nothing of the request, because the text of
// a decoder can quote the value.
func readNewSecret(
	checker *wirecheck.Checker, writer http.ResponseWriter, request *http.Request,
) (secrets.NewSecret, error) {
	var asked secrets.NewSecret

	raw, err := readBody(writer, request, dryRunQuery)
	if err != nil {
		return asked, err
	}

	body, err := wirecheck.Decode[serverv1.NewSecret](checker, "NewSecret", raw)
	if dryRun := request.URL.RawQuery == dryRunQuery; err != nil || dryRun != (body.Value == nil) {
		return asked, errInvalidRequest
	}

	asked.Record.Name, asked.Record.Type = body.Name, secret.Type(body.Type)
	asked.SkipCheck = body.SkipCheck != nil && *body.SkipCheck

	if body.Value != nil {
		asked.Value, err = decodeValue(*body.Value)
	}

	return asked, err
}

func decodeValue(encoded string) (port.SecretValue, error) {
	value, err := base64.StdEncoding.DecodeString(encoded)

	switch {
	case err != nil:
		err = errInvalidRequest
	case len(value) == 0:
		err = secrets.ErrEmptyValue
	case len(value) > maxSecretValue:
		err = secret.ErrSecretTooLarge
	}

	return port.NewSecretValue(value), err
}
