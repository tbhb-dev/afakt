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
}

// RegisterNewSecret adds the route that creates a secret, for the same callers as
// RegisterSecrets. The end of ctx cancels the open requests. The records that the
// creator gets have a name and a type, and no project.
func RegisterNewSecret(
	ctx context.Context, mux *http.ServeMux, log *slog.Logger, creator SecretCreator, uid int,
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

		asked.Actor = "uid:" + strconv.Itoa(uid)

		// ServeListener's limit is for short requests. The one for reading ends with the body.
		err = http.NewResponseController(writer).SetWriteDeadline(time.Now().Add(newSecretAnswer))
		if err != nil {
			return 0, nil, fmt.Errorf("extend request: %w", err)
		}

		use, cancel := context.WithTimeout(request.Context(), newSecretLimit)
		defer cancel()
		defer context.AfterFunc(ctx, cancel)()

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

// readBody reads the body of a request that takes no query. Without that check, a
// request for a dry run would create something.
func readBody(writer http.ResponseWriter, request *http.Request) ([]byte, error) {
	raw, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, maxRequest))
	if _, large := errors.AsType[*http.MaxBytesError](err); large {
		return nil, errRequestTooLarge
	}

	if err != nil || request.URL.RawQuery != "" {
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

	raw, err := readBody(writer, request)
	if err != nil {
		return asked, err
	}

	body, decodeErr := wirecheck.Decode[serverv1.NewSecret](checker, "NewSecret", raw)
	value, valueErr := base64.StdEncoding.DecodeString(body.Value)
	asked.Value = port.NewSecretValue(value)

	switch {
	case errors.Join(decodeErr, valueErr) != nil:
		return asked, errInvalidRequest
	case len(value) == 0:
		return asked, secrets.ErrEmptyValue
	case len(value) > maxSecretValue:
		return asked, port.ErrSecretTooLarge
	}

	asked.Record.Name, asked.Record.Type = body.Name, secret.Type(body.Type)
	asked.SkipCheck = body.SkipCheck != nil && *body.SkipCheck

	return asked, nil
}
