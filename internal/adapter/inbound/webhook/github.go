// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhook

import (
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"go.tbhb.dev/afakt/internal/domain/event"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// The limits of what the receiver reads and accepts. The design is
// knowledge/engineering/architecture/github-webhooks/receiving.md.
const (
	maxPayload = 5 << 20
	// maxBodies is how many bodies the receiver holds at once.
	maxBodies = 10
	// signedPerSecond is the rate of signed webhooks, and their burst.
	signedPerSecond = 100
	// refusalLogTime is the shortest time between two log lines about refused webhooks.
	refusalLogTime = time.Minute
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
	Number      jsontext.Value `json:"number"`
	Repository  identified     `json:"repository"`
	PullRequest struct {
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

// GitHub publishes an event for each pull_request webhook that key's value signed, and
// answers 202 only if publish succeeds. All requests share the handler's limits.
func GitHub(
	log *slog.Logger, key func() secret.Bytes, publish func(context.Context, event.External) error,
) http.HandlerFunc {
	refused := new(refusals)
	refused.counts, refused.sometimes.Interval = map[int]int{}, refusalLogTime

	intake := &receiver{
		log: log, key: key, publish: publish, refused: refused,
		places: make(chan *bytes.Buffer, maxBodies),
		signed: rate.NewLimiter(signedPerSecond, signedPerSecond),
	}
	for range maxBodies {
		intake.places <- new(bytes.Buffer)
	}

	return intake.serve
}

type receiver struct {
	log     *slog.Logger
	key     func() secret.Bytes
	publish func(context.Context, event.External) error
	// places has a buffer for each body that the receiver can still take.
	places  chan *bytes.Buffer
	signed  *rate.Limiter
	refused *refusals
}

// serve checks a request from the cheapest check to the dearest.
func (r *receiver) serve(writer http.ResponseWriter, req *http.Request) {
	arrived := time.Now()
	// Once for each request: a second call can return nothing, and anybody can sign with that.
	key := r.key().Reveal()

	body, refusal := r.admit(req, key)
	if refusal != 0 {
		r.refuseUnread(writer, req, refusal)

		return
	}

	body = emptied(body, req.ContentLength)
	// Nothing may keep a part of the body, because the next request overwrites it.
	defer func() { r.places <- body }()

	refusal = readSigned(writer, req, key, body)
	// This limit comes after the signature, so that false requests don't use it up.
	if refusal == 0 && !r.signed.Allow() {
		refusal = http.StatusServiceUnavailable
	}

	if refusal != 0 {
		r.refuse(writer, req, refusal, "")

		return
	}

	r.accept(writer, req, body.Bytes(), arrived)
}

// admit takes a place for the body of req, or returns the status that refuses it unread.
func (r *receiver) admit(req *http.Request, key []byte) (*bytes.Buffer, int) {
	switch {
	case len(key) == 0 || req.Header.Get("X-Hub-Signature-256") == "":
		return nil, http.StatusUnauthorized
	case req.ContentLength > maxPayload:
		return nil, http.StatusRequestEntityTooLarge
	}

	select {
	case body := <-r.places:
		return body, 0
	default:
		return nil, http.StatusServiceUnavailable
	}
}

// accept publishes the event of a signed webhook.
func (r *receiver) accept(
	writer http.ResponseWriter, req *http.Request, body []byte, arrived time.Time,
) {
	// Nothing signs the headers, so the event's name stays out of the log.
	if req.Header.Get("X-Github-Event") != "pull_request" {
		writer.WriteHeader(http.StatusNoContent)

		return
	}

	changed, wrong := translate(req.Header.Get("X-Github-Delivery"), body)
	if wrong != "" {
		r.refuse(writer, req, http.StatusUnprocessableEntity, wrong)

		return
	}

	changed.Time = arrived

	ctx, cancel := context.WithDeadline(req.Context(), arrived.Add(publishTimeout))
	defer cancel()

	err := r.publish(ctx, changed)
	// ast-grep-ignore: fault-handling-002 -- GitHub gets 503, and its delivery list shows it.
	if err != nil {
		r.log.ErrorContext(ctx, "can't publish the event of a webhook",
			"delivery", req.Header.Get("X-Github-Delivery"), "error", err)
		writer.WriteHeader(http.StatusServiceUnavailable)

		return
	}

	writer.WriteHeader(http.StatusAccepted)
}

// refuseUnread refuses a request whose body the receiver doesn't read.
func (r *receiver) refuseUnread(writer http.ResponseWriter, req *http.Request, status int) {
	// Otherwise net/http reads up to 256 KiB of the body before it sends the answer.
	writer.Header().Set("Connection", "close")
	r.refuse(writer, req, status, "")
}

// refuse answers with status, and counts it. field names the value in the wrong form of
// a 422. It comes from afakt's own code, never from the sender.
func (r *receiver) refuse(writer http.ResponseWriter, req *http.Request, status int, field string) {
	writer.WriteHeader(status)
	r.refused.add(req.Context(), r.log, status, field)
}

// refusals counts the refused webhooks, by status, since the last log line about them.
type refusals struct {
	mu        sync.Mutex
	counts    map[int]int
	field     string
	sometimes rate.Sometimes
}

// add counts a refusal, and logs the counts at most once in refusalLogTime.
func (r *refusals) add(ctx context.Context, log *slog.Logger, status int, field string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.counts[status]++
	r.field = cmp.Or(field, r.field) // Only a 422 has one.

	r.sometimes.Do(func() {
		var counts []any
		for _, status := range []int{401, 413, 422, 503} {
			counts = append(counts, strconv.Itoa(status), r.counts[status])
		}

		if r.counts[http.StatusUnprocessableEntity] > 0 {
			counts = append(counts, "field", r.field)
		}

		log.WarnContext(ctx, "refused webhooks", counts...)
		clear(r.counts)
	})
}

// emptied returns an empty buffer with room for a body of the declared length, which is
// negative if it's unknown. It reuses body if that's large enough.
func emptied(body *bytes.Buffer, declared int64) *bytes.Buffer {
	if declared < 0 {
		declared = maxPayload
	}

	// ReadFrom grows a buffer with less room than bytes.MinRead, also before the end.
	need := int(declared) + bytes.MinRead
	if body.Cap() < need {
		return bytes.NewBuffer(make([]byte, 0, need)) // Grow may double the size.
	}

	body.Reset()

	return body
}

// readSigned reads the body of req into body, and returns 0 if key signed it, or else
// the status that refuses the request. The signature covers the body alone.
func readSigned(
	writer http.ResponseWriter, req *http.Request, key []byte, body *bytes.Buffer,
) int {
	_, err := body.ReadFrom(http.MaxBytesReader(writer, req.Body, maxPayload))
	if err != nil {
		if _, large := errors.AsType[*http.MaxBytesError](err); large {
			return http.StatusRequestEntityTooLarge
		}

		return http.StatusUnauthorized
	}

	if req.ContentLength >= 0 && int64(body.Len()) != req.ContentLength {
		return http.StatusUnauthorized
	}

	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(body.Bytes())

	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(req.Header.Get("X-Hub-Signature-256"))) {
		return http.StatusUnauthorized
	}

	return 0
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

	switch {
	case !number.Match(hook.Number):
		return none, "number"
	case !number.Match(hook.Repository.ID):
		return none, "repository.id"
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
		RepositoryID: string(hook.Repository.ID), Version: hook.PullRequest.Head.SHA,
		ChangedAt: changedAt,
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
