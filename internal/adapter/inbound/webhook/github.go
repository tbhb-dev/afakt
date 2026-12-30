// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/event"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	maxPayload = 5 << 20
	// publishTimeout starts when the handler does, so that a slow upload leaves time for
	// the 503 before the server's five seconds for a response end.
	publishTimeout = 4 * time.Second
)

// The forms of the values that an event takes from a webhook.
var (
	deliveryID = regexp.MustCompile("^[A-Za-z0-9-]{1,64}$")
	number     = regexp.MustCompile("^[1-9][0-9]{0,19}$")
	commitID   = regexp.MustCompile("^([0-9a-f]{40}|[0-9a-f]{64})$")
)

// pullRequestWebhook has only what the event needs. Text by a stranger, such as a title,
// then never gets into a variable.
//
//nolint:tagliatelle // GitHub specifies snake_case fields.
type pullRequestWebhook struct {
	Number       jsontext.Value `json:"number"`
	Repository   identified     `json:"repository"`
	Installation *identified    `json:"installation"`
	PullRequest  struct {
		Head struct {
			SHA string `json:"sha"`
		} `json:"head"`
		UpdatedAt *string `json:"updated_at"`
	} `json:"pull_request"`
}

type identified struct {
	ID jsontext.Value `json:"id"`
}

var (
	_ error = (*http.MaxBytesError)(nil) // errortype: net/http returns it as a pointer.
	_ error = (*json.SemanticError)(nil) // errortype: json returns it as a pointer.
)

// GitHub publishes an event for each pull_request webhook that key signed. It answers
// 202 only if publish succeeds.
func GitHub(
	log *slog.Logger, key secret.Bytes, publish func(context.Context, event.External) error,
) http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		arrived := time.Now()

		body, refusal := signedBody(writer, req, key.Reveal())
		if refusal != 0 {
			writer.WriteHeader(refusal)

			return
		}

		// Nothing signs the headers, so the event's name stays out of the log.
		if req.Header.Get("X-Github-Event") != "pull_request" {
			writer.WriteHeader(http.StatusNoContent)

			return
		}

		changed, wrong := translate(req.Header.Get("X-Github-Delivery"), body)
		if wrong != "" {
			log.WarnContext(req.Context(), "a signed webhook has a value in the wrong form",
				"field", wrong)
			writer.WriteHeader(http.StatusUnprocessableEntity)

			return
		}

		changed.Time = arrived

		ctx, cancel := context.WithDeadline(req.Context(), arrived.Add(publishTimeout))
		defer cancel()

		err := publish(ctx, changed)
		// ast-grep-ignore: fault-handling-002 -- GitHub gets 503, and its delivery list shows it.
		if err != nil {
			log.ErrorContext(ctx, "can't publish the event of a webhook",
				"delivery", req.Header.Get("X-Github-Delivery"), "error", err)
			writer.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		writer.WriteHeader(http.StatusAccepted)
	}
}

// signedBody returns the body of a request that key signed, or else the status that
// refuses the request. The signature covers the body alone.
func signedBody(writer http.ResponseWriter, req *http.Request, key []byte) ([]byte, int) {
	signature := req.Header.Get("X-Hub-Signature-256")
	if len(key) == 0 || signature == "" {
		// Otherwise net/http reads up to 256 KiB of the body before it sends the answer.
		writer.Header().Set("Connection", "close")

		return nil, http.StatusUnauthorized
	}

	body, err := io.ReadAll(http.MaxBytesReader(writer, req.Body, maxPayload))
	if err != nil {
		if _, large := errors.AsType[*http.MaxBytesError](err); large {
			return nil, http.StatusRequestEntityTooLarge
		}

		return nil, http.StatusUnauthorized
	}

	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(body)

	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(signature)) {
		return nil, http.StatusUnauthorized
	}

	return body, 0
}

// translate returns the event of a signed pull_request webhook, without its time of
// arrival, or else the name of the value that has the wrong form.
func translate(delivery string, body []byte) (event.External, string) {
	var (
		none event.External
		hook pullRequestWebhook
	)

	if !deliveryID.MatchString(delivery) {
		return none, "X-GitHub-Delivery"
	}

	err := json.Unmarshal(body, &hook)
	if err != nil {
		return none, undecoded(err)
	}

	var installation jsontext.Value

	if hook.Installation != nil {
		installation = hook.Installation.ID
	}

	switch {
	case !number.Match(hook.Number):
		return none, "number"
	case !number.Match(hook.Repository.ID):
		return none, "repository.id"
	case hook.Installation != nil && !number.Match(installation):
		return none, "installation.id"
	case !commitID.MatchString(hook.PullRequest.Head.SHA):
		return none, "pull_request.head.sha"
	}

	changedAt, ok := optionalTime(hook.PullRequest.UpdatedAt)
	if !ok {
		return none, "pull_request.updated_at"
	}

	return event.External{
		ID: "github:" + delivery, System: "github", Source: "https://github.com",
		Time: time.Time{}, Kind: "pull", Record: string(hook.Number),
		RepositoryID: string(hook.Repository.ID), InstallationID: string(installation),
		Version: hook.PullRequest.Head.SHA, ChangedAt: changedAt,
	}, ""
}

// optionalTime returns the time that text has in RFC 3339, or the zero time without text.
func optionalTime(text *string) (time.Time, bool) {
	if text == nil {
		return time.Time{}, true
	}

	parsed, err := time.Parse(time.RFC3339, *text)

	return parsed, err == nil
}

// undecoded names the field that didn't decode. Only the pointer of a semantic error is
// safe to log, as it has names from pullRequestWebhook alone. Other errors quote the input.
func undecoded(err error) string {
	semantic, ok := errors.AsType[*json.SemanticError](err)
	if !ok || semantic.JSONPointer == "" {
		return "body"
	}

	return strings.ReplaceAll(strings.TrimPrefix(string(semantic.JSONPointer), "/"), "/", ".")
}
