// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package auth_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	jsonFormat  = "json"
	human       = "human"
	unreadable  = `"code":"server-answer"`
	partial     = `{"code":"NotAllowed","detail":"` + pasted + `","status":"invalid"}`
	refusal     = `{"code":"InternalError","detail":"List unavailable."}`
	sessionPath = "/api/v1/auth/sessions"
	signInTime  = "2027-01-01T12:00:00Z"
	certEnd     = "2027-01-02T12:00:00Z"
	sessionList = `{"sessions":[{"id":"` + sessionID + `","computer":"` + hostname +
		`","signedInAt":"` + signInTime + `","certificateExpiresAt":"` + certEnd +
		`","token":"` + pasted + `","jwt":"` + signedPart + `"}]}`
)

func TestSessionAdministration(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, format, body, diagnostic string
		response, status               int
		text                           []string
	}{
		{"table", human, sessionList, "", http.StatusOK, 0, []string{`studio\x1b[2J\nnext\u0430`, sessionID}},
		{"json", jsonFormat, sessionList, "", http.StatusOK, 0, []string{sessionID, signInTime, certEnd}},
		{"empty", human, `{"sessions":[]}`, "No sign-ins.\n", http.StatusOK, 0, nil},
		{"empty json", jsonFormat, `{"sessions":[]}`, "", http.StatusOK, 0, []string{`"sessions":[]`}},
		{"missing", jsonFormat, "{}", unreadable, http.StatusOK, 1, nil},
		{"bad date", jsonFormat, strings.ReplaceAll(sessionList, signInTime, signedPart), unreadable, http.StatusOK, 1, nil},
		{"certificate date", jsonFormat, strings.ReplaceAll(sessionList, certEnd, pasted), unreadable, http.StatusOK, 1, nil},
		{"invalid JSON", jsonFormat, `{"sessions":` + pasted, unreadable, http.StatusOK, 1, nil},
		{"invalid problem", jsonFormat, partial, unreadable, http.StatusForbidden, 1, nil},
		{"refused", human, refusal, "error: internal-error: List unavailable.\n", http.StatusInternalServerError, 1, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.Method != http.MethodGet || request.URL.Path != sessionPath {
					t.Errorf("unexpected request %s %s", request.Method, request.URL.Path)
				}

				contentType := "application/json"
				if test.response != http.StatusOK {
					contentType = "application/problem+json"
				}

				writer.Header().Set("Content-Type", contentType)
				writer.WriteHeader(test.response)
				_, _ = io.WriteString(writer, test.body)
			})

			server := httptest.NewServer(handler)
			defer server.Close()

			status, out, diagnostic := execute(t, server, listWord, "--format="+test.format)
			if status != test.status || (len(test.text) == 0 && out != "") {
				t.Error("unexpected sign-in list result")
			}

			checkSessionOutput(t, test.text, test.diagnostic, out, diagnostic)
		})
	}
}

func checkSessionOutput(t *testing.T, want []string, message, out, diagnostic string) {
	t.Helper()

	for _, text := range want {
		if !strings.Contains(out, text) {
			t.Errorf("missing %q", text)
		}
	}

	for _, secret := range []string{"example_string", signedPart, "\x1b", "\nnext"} {
		if strings.Contains(out+diagnostic, secret) {
			t.Fatal("unsafe sign-in list output")
		}
	}

	if !strings.Contains(diagnostic, message) || (message == "" && diagnostic != "") {
		t.Errorf("unexpected diagnostic %q", diagnostic)
	}
}
