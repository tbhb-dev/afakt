// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/sockets"
)

const (
	tooLarge      = http.StatusRequestEntityTooLarge
	unprocessable = http.StatusUnprocessableEntity
	unavailable   = http.StatusServiceUnavailable
	cancelled     = string(secret.Cancelled)
	badRequest    = "invalid-request"
	storeDown     = "secret-store-unavailable"
	nameRule      = "a name has 1 to 63 of a-z, 0-9, and hyphens, and starts with a letter"
)

var errNotAllowed = errors.New("not-allowed")

// secretHandler returns a status and a body, or an error for secretProblem.
type secretHandler func(http.ResponseWriter, *http.Request) (int, any, error)

// secretRoutes returns what adds one route for the server's own user, such as one for
// secrets. It checks the caller before anything else.
func secretRoutes(mux *http.ServeMux, log *slog.Logger, uid int) func(string, secretHandler) {
	return func(pattern string, answer secretHandler) {
		mux.HandleFunc(pattern, func(writer http.ResponseWriter, request *http.Request) {
			status, body, err := 0, any(nil), errNotAllowed
			if caller, known := request.Context().Value(callerKey{}).(int); known && caller == uid {
				status, body, err = answer(writer, request)
			} else {
				// Without this, net/http reads the body before it sends the answer.
				writer.Header().Set("Connection", "close")
			}

			writer.Header().Set("Cache-Control", "no-store")

			if err == nil && writeUnencoded(writer, status, body) {
				return
			}

			writer.Header().Set("Content-Type", "application/json")

			if err != nil {
				writer.Header().Set("Content-Type", "application/problem+json")

				status, body = problemBody(request.Context(), log, err)
			}

			writer.WriteHeader(status)
			// The caller has gone if this fails.
			_ = json.NewEncoder(writer).Encode(body) //nolint:errchkjson // Only the API's types.
		})
	}
}

// problemBody is secretProblem, with what a problem of its own adds to it.
func problemBody(ctx context.Context, log *slog.Logger, err error) (int, any) {
	status, problem := secretProblem(ctx, log, err)

	held, has := errors.AsType[*worker.HasWorkloadsError](err)
	if !has {
		return status, problem
	}

	return status, serverv1.WorkerHasWorkloads{
		Title: problem.Title, Status: problem.Status, Code: problem.Code,
		Detail: problem.Detail, TraceID: problem.TraceID, Workloads: heldBody(held.Held),
	}
}

// rawBody is an answer of bytes that the server doesn't interpret.
type rawBody []byte

// writeUnencoded writes an answer that has no JSON: one without a body, or one of
// raw bytes. It says whether this was one.
func writeUnencoded(writer http.ResponseWriter, status int, body any) bool {
	data, raw := body.(rawBody)

	switch {
	case status == http.StatusNoContent:
		writer.WriteHeader(status)
	case raw:
		writer.Header().Set("Content-Type", "application/octet-stream")
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("Content-Length", strconv.Itoa(len(data)))
		writer.WriteHeader(status)
		_, _ = writer.Write(data) // The caller has gone if this fails.
	default:
		return false
	}

	return true
}

// SecretService shows the records of secrets that aren't deleted.
type SecretService interface {
	List(ctx context.Context) ([]secret.Secret, error)
	View(ctx context.Context, secretID string) (secret.Secret, error)
}

// RegisterSecrets adds the routes of secrets. They answer only a caller that
// came through a Unix socket of ServeListener and runs as the user uid.
func RegisterSecrets(mux *http.ServeMux, log *slog.Logger, service SecretService, uid int) {
	handle := secretRoutes(mux, log, uid)

	handle("GET /api/v1/secrets", func(_ http.ResponseWriter, r *http.Request) (int, any, error) {
		records, err := service.List(r.Context())

		body := serverv1.SecretList{Secrets: make([]serverv1.Secret, 0, len(records))}
		for _, record := range records {
			body.Secrets = append(body.Secrets, secretBody(record))
		}

		return http.StatusOK, body, err
	})
	handle("GET /api/v1/secrets/{id}", func(
		_ http.ResponseWriter, r *http.Request,
	) (int, any, error) {
		record, err := service.View(r.Context(), r.PathValue("id"))

		return http.StatusOK, secretBody(record), err
	})
}

// The first match counts. An ended context comes before the store that it stopped. A
// code without a cause comes only from a provider's error.
//
//nolint:gochecknoglobals // Go has no constant slices.
var secretProblems = []struct {
	cause         error
	status        int
	code, message string
}{
	{errNotAllowed, http.StatusForbidden, "not-allowed", "this is served only on " +
		"the server's Unix socket, to its own user"},
	{workload.ErrNotFound, http.StatusNotFound, "not-found", "no such workload"},
	{worker.ErrNotFound, http.StatusNotFound, "worker-not-found", "no such worker"},
	{worker.ErrStale, http.StatusPreconditionFailed, "revision-mismatch", "the worker " +
		"changed or was replaced, so read it again"},
	{worker.ErrHasWorkloads, http.StatusConflict, "worker-has-workloads", "the server " +
		"still has workloads on this worker, so it removed nothing"},
	{errNoWorkerTag, http.StatusPreconditionRequired, "precondition-required", "If-Match " +
		"needs the ETag from a read of the worker"},
	{worker.ErrInvalidLabel, http.StatusBadRequest, badRequest, "a label has a key such as " +
		"network and a value of letters, digits, _, . and -, and os, architecture and " +
		"hypervisor belong to the worker"},
	{worker.ErrNoLabel, http.StatusBadRequest, badRequest, "the worker lacks a label that " +
		"the request replaces or removes"},
	{worker.ErrTooManyLabels, http.StatusBadRequest, badRequest, "a worker has 64 labels " +
		"from people at most"},
	{errNoWorkers, unavailable, "workers-unavailable", "this server holds no lock on its " +
		"database, so it has no workers. Behind a connection pooler, start it with " +
		"--postgres-direct-url"},
	{llmprofile.ErrNotFound, http.StatusNotFound, "profile-not-found", "no such LLM profile"},
	{llmprofile.ErrInvalidID, http.StatusNotFound, "id-prefix-mismatch", "not an LLM profile's ID"},
	{llmprofile.ErrInvalidRef, http.StatusBadRequest, badRequest, "a name is PROVIDER:NAME"},
	{llmprofile.ErrInvalidName, http.StatusBadRequest, badRequest, nameRule},
	{llmprofile.ErrExists, http.StatusConflict, "profile-exists", "this LLM profile exists"},
	{llmprofile.ErrStale, http.StatusPreconditionFailed, "revision-mismatch", "the LLM profile " +
		"changed or was replaced, so view it again"},
	{errNoPrecondition, http.StatusPreconditionRequired, "precondition-required", "If-Match " +
		"needs the ETag from a view of the LLM profile"},
	{llmprofile.ErrUnknownProvider, unprocessable, "unknown-provider", "no such LLM provider"},
	{llmprofile.ErrSecretTypeMismatch, unprocessable, "secret-type-mismatch", "the LLM " +
		"provider takes another type of secret"},
	{secret.ErrNotFound, http.StatusNotFound, "secret-not-found", "no such secret"},
	{typeid.ErrID, http.StatusNotFound, "secret-not-found", "no such secret"},
	{llmprofile.ErrNotReady, unprocessable, "profile-not-ready", "the LLM profile is not ready"},
	{agent.ErrLaunchNotFound, http.StatusNotFound, "launch-not-found", "no such agent launch"},
	{agent.ErrLaunchUnacknowledged, unavailable, "temporal-unavailable", "Temporal did not " +
		"acknowledge the launch. The workflow may have started. Read the result at Location " +
		"before you submit again"},
	{errInvalidRequest, http.StatusBadRequest, badRequest, "the request isn't valid"},
	{agent.ErrInvalidLaunch, http.StatusBadRequest, badRequest, "the request isn't valid"},
	{agent.ErrUnsupportedRepository, unprocessable, "unsupported-repository", "the server " +
		"can't read this commit in this folder"},
	{agent.ErrPromptTooLarge, tooLarge, "prompt-too-large", agent.ErrPromptTooLarge.Error()},
	{secret.ErrNameTaken, http.StatusConflict, "secret-exists", "another secret has this name"},
	{errRequestTooLarge, tooLarge, "request-too-large", "the request is too large"},
	{secret.ErrSecretTooLarge, tooLarge, "secret-too-large", "the value is over the size limit"},
	{secret.ErrInvalidName, unprocessable, "invalid-name", nameRule},
	{secrets.ErrUnknownType, unprocessable, "unknown-type", "afakt has no such secret type"},
	{secrets.ErrTypeUnavailable, unprocessable, "type-unavailable", "no provider has this type"},
	{secrets.ErrEmptyValue, unprocessable, "value-invalid", "this isn't a whole secret value"},
	{nil, unprocessable, "value-refused", "the vendor refuses the value"},
	{nil, unprocessable, "tool-missing", "the vendor's tool isn't installed"},
	{nil, unprocessable, "tool-untested", "afakt doesn't accept this version of the tool"},
	{nil, unprocessable, "tool-failed", "the vendor's tool failed"},
	{nil, http.StatusBadGateway, "check-failed", "the server couldn't check the value"},
	{secrets.ErrAuditUnavailable, unavailable, "audit-unavailable", "the audit log failed"},
	// Only a create and its dry run reach the store, so these three can name it.
	{secret.ErrSecretStoreLocked, unavailable, "secret-store-locked", "the keychain is locked, " +
		"so the server didn't create the secret. Log in at the Mac, or run security " +
		"unlock-keychain, and try again"},
	{secret.ErrSecretStoreUnanswered, unavailable, "secret-store-unanswered", "the keychain " +
		"didn't answer in time, so the server didn't create the secret. If the Mac shows a " +
		"window about afakt, choose Always Allow there, and try again"},
	{secret.ErrSecretStoreDenied, unavailable, "secret-store-denied", "macOS refused access to " +
		"the keychain, so the server didn't create the secret. Try again, and choose Always " +
		"Allow if the Mac asks"},
	{context.Canceled, unavailable, cancelled, "the request was cancelled"},
	{workload.ErrContentTooLarge, tooLarge, "content-too-large", "an input has at most 8 MiB"},
	{workload.ErrContentSize, http.StatusBadRequest, "content-size-mismatch", "the body " +
		"doesn't have the length that size gives"},
	{workload.ErrContentDigest, http.StatusBadRequest, "content-digest-mismatch", "the body " +
		"doesn't have this digest"},
	{workload.ErrContentBusy, http.StatusTooManyRequests, "content-writes-busy", "the server " +
		"is storing four inputs already, so try again shortly"},
	{agent.ErrLaunchUnavailable, unavailable, "temporal-unavailable", "Temporal didn't answer"},
	{context.DeadlineExceeded, http.StatusGatewayTimeout, "timeout", "this took too long"},
	{secret.ErrNoSecretStore, unavailable, storeDown, "this server can't " +
		"create secrets, because it has no store for them. Set AFAKT_SECRET_KEY_FILE " +
		"to a key file, and restart the server"},
	{secrets.ErrPostgres, unavailable, storeDown, "this server can't create " +
		"secrets, because it uses PostgreSQL and has no key to encrypt them. Set " +
		"AFAKT_SECRET_KEY_FILE to a key file, and restart the server"},
	{secret.ErrSecretStoreUnavailable, unavailable, storeDown, "the store " +
		"failed, see the server's log"},
	{workload.ErrContentStoreFull, http.StatusInsufficientStorage, "content-store-full", "the " +
		"store for workload content is full. It has room again once content expires"},
	{workload.ErrContentStoreUnavailable, unavailable, "content-store-unavailable", "the server " +
		"can't use the store for workload content, see its log"},
	{workload.ErrContentDamaged, http.StatusInternalServerError, "content-damaged", "stored " +
		"content is damaged or gone"},
	{
		workload.ErrOutputOffset, http.StatusRequestedRangeNotSatisfiable, "output-offset-past-end",
		"the offset is behind what's stored of the stream",
	},
	{workload.ErrNoImageToken, unprocessable, "image-token-missing", "The server has no usable " +
		"checked token. As tbhb-agent, create a classic GitHub token with only read:packages " +
		"and an end date. Store it as afakt-secret-create(1) describes, using a new name if " +
		"the previous record still exists."},
	{workload.ErrImageRefused, http.StatusBadGateway, "image-token-refused", "Check that " +
		"tbhb-agent can read the package. If it can, create a replacement token and store it " +
		"under a new name as afakt-secret-create(1) describes."},
	{workload.ErrImageNotFound, http.StatusNotFound, "image-not-found", "Check the tag or digest " +
		"with the publisher and confirm that tbhb-agent can read the package."},
	{workload.ErrImageUnsigned, http.StatusBadGateway, "image-not-signed", "The server couldn't " +
		"verify the publishing workflow's signature. Ask the publisher to check the signing " +
		"run and publish a correctly signed version."},
	{workload.ErrImagePull, http.StatusBadGateway, "image-pull-failed", "Check the server's log " +
		"for the download failure. Check available disk space and connectivity to GitHub and " +
		"Sigstore, then retry."},
}

// secretProblem answers an error in words that hold nothing of the error's text, except
// the detail of a provider's error, which is in afakt's own words.
func secretProblem(ctx context.Context, log *slog.Logger, err error) (int, serverv1.Error) {
	provider, isProvider := errors.AsType[*secret.Error](err)
	status := http.StatusInternalServerError
	trace := [16]byte{}

	var body serverv1.Error

	body.Code, body.Detail = "internal-error", "the server's log says what failed"

	for _, known := range secretProblems {
		if errors.Is(err, known.cause) || isProvider && known.code == string(provider.Code) {
			status, body.Code, body.Detail = known.status, known.code, known.message

			break
		}
	}

	if isProvider && provider.Detail != "" {
		body.Detail = provider.Detail
	}

	rand.Read(trace[:])

	body.Title, body.Status = http.StatusText(status), status
	body.TraceID, body.Errors = hex.EncodeToString(trace[:]), fieldErrors(err, body.Detail)

	if status >= http.StatusInternalServerError && body.Code != cancelled {
		log.ErrorContext(ctx, "request failed", "error", err, "trace_id", body.TraceID)
	}

	return status, body
}

// secretChanged reports that a secret became unusable after somebody looked up its ID.
func secretChanged(err error) bool {
	return errors.Is(err, secret.ErrNotFound) || errors.Is(err, secrets.ErrUnusable)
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
	uid, err := callerUID(conn)
	if err != nil {
		return ctx
	}

	return context.WithValue(ctx, callerKey{}, uid)
}

// callerUID returns the user ID of the process at the other end of a Unix socket.
// It fails for any other connection, and on systems that can't say who connects.
func callerUID(conn net.Conn) (int, error) {
	socket, ok := conn.(*net.UnixConn)
	if !ok {
		return 0, errors.ErrUnsupported
	}

	raw, err := socket.SyscallConn()
	if err != nil {
		return 0, err //nolint:wrapcheck // Callers only ask whether it failed.
	}

	var (
		uid     int
		unknown error
	)

	err = raw.Control(func(fd uintptr) { uid, unknown = sockets.Peer(fd) })

	return uid, errors.Join(err, unknown)
}
