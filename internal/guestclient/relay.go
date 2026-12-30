// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestclient

import (
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// ownCalls starts the paths of the calls on the connections of the guest's programs. The program that holds the
// guest's connection takes those for itself, so a relay refuses them.
const ownCalls = "/v1/connections"

// Relay serves the guest's API to another program, and passes each call on to the guest of this session, streams
// included. That program calls it with a session from [ConnectPlain]. The limits on what the guest sends hold for each
// call. It passes on only the calls that this client knows, and none on the connections of the guest's programs.
func (s *Session) Relay() http.Handler {
	return http.HandlerFunc(s.relay)
}

func (s *Session) relay(writer http.ResponseWriter, request *http.Request) {
	_, pattern := s.sends.mux.Handler(request)
	method, route, _ := strings.Cut(pattern, " ")

	if _, known := s.sends.routes[pattern]; !known || method != request.Method ||
		strings.HasPrefix(route, ownCalls) || path.Clean(request.URL.Path) != request.URL.Path {
		refuseRelayed(writer, errRoute)

		return
	}

	response, err := s.sends.RoundTrip(s.relayed(request))
	if err != nil {
		refuseRelayed(writer, err)

		return
	}

	defer func() { _ = response.Body.Close() }()

	passOn(writer, response)
}

// relayed is the request for the guest: the method, the path, the query and the body of the caller's, and of its
// headers only the kind of the body.
func (s *Session) relayed(request *http.Request) *http.Request {
	out := request.Clone(request.Context())
	out.URL = new(url.URL)
	out.URL.Scheme, out.URL.Host = s.scheme, "guest"
	out.URL.Path, out.URL.RawPath, out.URL.RawQuery = request.URL.Path, request.URL.RawPath, request.URL.RawQuery
	out.Host, out.RequestURI, out.Trailer, out.Header = "guest", "", nil, http.Header{}

	kind := request.Header.Get("Content-Type")
	if kind != "" {
		out.Header.Set("Content-Type", kind)
	}

	if request.ContentLength == 0 {
		out.Body = nil
	}

	return out
}

// passOn sends the guest's answer, each piece as it arrives. An answer that breaks off resets the caller's stream, so
// it never looks whole.
func passOn(writer http.ResponseWriter, response *http.Response) {
	if response.StatusCode == http.StatusNoContent {
		writer.WriteHeader(http.StatusNoContent)

		return
	}

	writer.Header().Set("Content-Type", response.Header.Get("Content-Type"))
	writer.WriteHeader(response.StatusCode)

	controller := http.NewResponseController(writer)
	// The caller waits for the headers, and the body of a wait or of a stream can take hours.
	_ = controller.Flush()

	_, err := io.Copy(flushed{writer, controller}, response.Body)
	// Output without an exit event ends the stream as the guest ended it, so that the caller sees the same.
	if err != nil && !errors.Is(err, ErrOutputLost) {
		panic(http.ErrAbortHandler)
	}
}

// flushed sends each piece on at once.
type flushed struct {
	to         io.Writer
	controller *http.ResponseController
}

// Write passes an error on unchanged, as a writer does.
func (f flushed) Write(piece []byte) (int, error) {
	count, err := f.to.Write(piece)
	if err == nil {
		err = f.controller.Flush()
	}

	return count, err
}

// refuseRelayed answers a call that didn't reach the guest, or that the guest refused. Apart from the guest's own
// refusal, the text is fixed.
func refuseRelayed(writer http.ResponseWriter, failed error) {
	status, refusal := http.StatusBadGateway, Error{
		Reason: "relay_failed", Message: "the call to the guest failed",
	}

	guest, refused := errors.AsType[*GuestError](failed)

	switch {
	case refused && guest.Status >= http.StatusBadRequest:
		status = guest.Status
		refusal = Error{Reason: guest.Reason, Message: strings.ToValidUTF8(guest.Message, "")}
	case errors.Is(failed, errRoute):
		status = http.StatusNotFound
		refusal = Error{Reason: "not_relayed", Message: "this call isn't passed on to the guest"}
	case errors.Is(failed, ErrBusy):
		status = http.StatusTooManyRequests
		refusal = Error{Reason: "too_many_requests", Message: ErrBusy.Error()}
	case errors.Is(failed, ErrSlow):
		status = http.StatusGatewayTimeout
		refusal = Error{Reason: "guest_slow", Message: ErrSlow.Error()}
	case errors.Is(failed, ErrSessionEnded), errors.Is(failed, ErrViolation):
		refusal = Error{Reason: "session_ended", Message: ErrSessionEnded.Error()}
	}

	data, err := json.Marshal(refusal)
	if err != nil {
		data = nil
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)

	_, _ = writer.Write(data) // The caller is gone, and there's nobody to tell.
}
