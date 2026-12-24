// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/typeid"
)

var errNotAllowed = errors.New("not-allowed")

// RegisterSecrets adds the routes of secrets. They answer only a caller that
// came through a Unix socket of ServeListener and runs as the user uid.
func RegisterSecrets(mux *http.ServeMux, log *slog.Logger, service *secrets.Service, uid int) {
	handle := func(pattern string, read func(*http.Request) (any, error)) {
		mux.HandleFunc(pattern, func(writer http.ResponseWriter, request *http.Request) {
			var body any

			err := errNotAllowed
			if caller, known := request.Context().Value(callerKey{}).(int); known && caller == uid {
				body, err = read(request)
			}

			status := http.StatusOK
			if err != nil {
				status, body = secretProblem(request.Context(), log, err)
			}

			writer.Header().Set("Content-Type", "application/json")
			writer.WriteHeader(status)
			// The caller has gone if this fails.
			_ = json.NewEncoder(writer).Encode(body) //nolint:errchkjson // Only the API's types.
		})
	}

	handle("GET /api/v1/secrets", func(r *http.Request) (any, error) {
		records, err := service.List(r.Context())

		body := serverv1.SecretList{Secrets: make([]serverv1.Secret, 0, len(records))}
		for _, record := range records {
			body.Secrets = append(body.Secrets, secretBody(record))
		}

		return body, err //nolint:wrapcheck // No answer holds the text of an error.
	})
	handle("GET /api/v1/secrets/{id}", func(r *http.Request) (any, error) {
		record, err := service.View(r.Context(), r.PathValue("id"))

		return secretBody(record), err
	})
}

// secretProblem answers an error in words that hold nothing of the error's text.
func secretProblem(ctx context.Context, log *slog.Logger, err error) (int, serverv1.Error) {
	switch {
	case errors.Is(err, errNotAllowed):
		return http.StatusForbidden, serverv1.Error{
			Code:    "not-allowed",
			Message: "secrets are served only on the server's Unix socket, to its own user",
		}
	case errors.Is(err, secret.ErrNotFound), errors.Is(err, typeid.ErrID):
		return http.StatusNotFound,
			serverv1.Error{Code: "secret-not-found", Message: "no such secret"}
	default:
		log.ErrorContext(ctx, "secret request failed", "error", err)

		return http.StatusInternalServerError,
			serverv1.Error{Code: "internal-error", Message: "the server's log says what failed"}
	}
}

func secretBody(record secret.Secret) serverv1.Secret {
	optional := func(text string) *string {
		if text == "" {
			return nil
		}

		return &text
	}
	stamp := func(instant time.Time) string {
		if instant.IsZero() {
			return ""
		}

		return instant.UTC().Format(time.RFC3339)
	}

	return serverv1.Secret{
		Id: record.ID, Name: record.Name, Type: string(record.Type),
		State: string(record.State), StateReason: optional(record.StateReason),
		Version:  int(record.Version),  //nolint:gosec // Versions count rotations.
		Revision: int(record.Revision), //nolint:gosec // Revisions count changes.
		Expiry:   string(record.Expiry), ExpiresAt: optional(stamp(record.ExpiresAt)),
		CreatedAt: stamp(record.CreatedAt), RotatedAt: optional(stamp(record.RotatedAt)),
	}
}

// callerKey holds the user ID of the process at the other end of a Unix socket.
type callerKey struct{}

// withCaller adds that user ID to the context of a connection's requests. Other
// connections, and systems that can't say who connects, get none.
func withCaller(ctx context.Context, conn net.Conn) context.Context {
	socket, ok := conn.(*net.UnixConn)
	if !ok {
		return ctx
	}

	raw, err := socket.SyscallConn()
	if err != nil {
		return ctx
	}

	var (
		uid     int
		unknown error
	)

	err = raw.Control(func(fd uintptr) { uid, unknown = peerUID(fd) })
	if errors.Join(err, unknown) != nil {
		return ctx
	}

	return context.WithValue(ctx, callerKey{}, uid)
}
