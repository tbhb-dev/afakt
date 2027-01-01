// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package auth_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	sessionPath = "/api/v1/auth/sessions"
	signInTime  = "2027-01-01T12:00:00Z"
	certEnd     = "2027-01-02T12:00:00Z"
	sessionList = `{"sessions":[{"id":"` + sessionID + `","computer":"` + hostname +
		`","signedInAt":"` + signInTime + `","certificateExpiresAt":"` + certEnd +
		`","token":"` + pasted + `","jwt":"` + signedPart + `"}]}`
)

func TestSessionAdministration(t *testing.T) {
	t.Parallel()

	var removed atomic.Bool

	server := httptest.NewServer(
		http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			serveSessions(t, writer, request, &removed)
		}),
	)
	defer server.Close()

	for _, test := range []struct {
		args    []string
		text    []string
		status  int
		removed bool
	}{
		{[]string{listWord}, []string{`studio\x1b[2J\nnext`, sessionID, signInTime, certEnd}, 0, false},
		{[]string{listWord, jsonFlag}, []string{sessionID, signInTime, certEnd}, 0, false},
		{[]string{deleteWord, sessionID, dryRunFlag}, []string{"Would end sign-in " + sessionID}, 0, false},
		{[]string{deleteWord, pasted}, []string{"usage"}, 1, false},
		{[]string{deleteWord, sessionID}, []string{"Ended sign-in " + sessionID}, 0, true},
		{[]string{listWord, jsonFlag}, []string{`"sessions":[]`}, 0, true},
		{[]string{deleteWord, sessionID, dryRunFlag}, []string{"No sign-in has this ID."}, 1, true},
	} {
		status, out, diagnostic := execute(t, server, test.args...)
		if status != test.status || removed.Load() != test.removed {
			t.Error("unexpected sign-in administration result")
		}

		for _, text := range test.text {
			if !strings.Contains(out+diagnostic, text) {
				t.Errorf("missing %q", text)
			}
		}

		for _, secret := range []string{"example_string", signedPart, "\x1b", "\nnext"} {
			if strings.Contains(out+diagnostic, secret) {
				t.Errorf("unsafe output for %v", test.args)
			}
		}
	}
}

func serveSessions(
	t *testing.T,
	writer http.ResponseWriter,
	request *http.Request,
	removed *atomic.Bool,
) {
	t.Helper()

	writer.Header().Set("Content-Type", "application/json")

	switch {
	case request.Method == http.MethodGet && request.URL.Path == sessionPath:
		body := sessionList
		if removed.Load() {
			body = `{"sessions":[]}`
		}

		_, _ = io.WriteString(writer, body)
	case request.Method == http.MethodDelete && request.URL.Path == sessionPath+"/"+sessionID:
		removed.Store(true)
		writer.WriteHeader(http.StatusNoContent)
	default:
		t.Errorf("unexpected request %s %s", request.Method, request.URL.Path)
		writer.WriteHeader(http.StatusBadRequest)
	}
}
