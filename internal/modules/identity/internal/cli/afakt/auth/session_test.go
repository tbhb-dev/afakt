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
		name, format, body string
		response, status   int
		text               []string
	}{
		{"human", "human", sessionList, http.StatusOK, 0, []string{`studio\x1b[2J\nnext`, sessionID, signInTime, certEnd}},
		{"json", jsonFormat, sessionList, http.StatusOK, 0, []string{sessionID, signInTime, certEnd}},
		{"missing", jsonFormat, "{}", http.StatusOK, 1, nil},
		{"sign-in date", jsonFormat, strings.ReplaceAll(sessionList, signInTime, signedPart), http.StatusOK, 1, nil},
		{"certificate date", jsonFormat, strings.ReplaceAll(sessionList, certEnd, pasted), http.StatusOK, 1, nil},
		{"refused", jsonFormat, pasted, http.StatusForbidden, 1, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.Method != http.MethodGet || request.URL.Path != sessionPath {
					t.Errorf("unexpected request %s %s", request.Method, request.URL.Path)
				}

				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(test.response)
				_, _ = io.WriteString(writer, test.body)
			})

			server := httptest.NewServer(handler)
			defer server.Close()

			status, out, diagnostic := execute(t, server, listWord, "--format="+test.format)
			if status != test.status || (status != 0 && out != "") {
				t.Error("unexpected sign-in list result")
			}

			checkSessionOutput(t, test.text, out, diagnostic)
		})
	}
}

func checkSessionOutput(t *testing.T, want []string, out, diagnostic string) {
	t.Helper()

	for _, text := range want {
		if !strings.Contains(out, text) {
			t.Errorf("missing %q", text)
		}
	}

	for _, secret := range []string{"example_string", signedPart, "\x1b", "\nnext"} {
		if strings.Contains(out+diagnostic, secret) {
			t.Error("unsafe sign-in list output")
		}
	}
}
