// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi/workloadapitest"
	"go.tbhb.dev/afakt/internal/platform/egress"
)

func FuzzCredentialAnswer(f *testing.F) {
	f.Add([]byte(`{"credentials":[]}`))
	f.Add([]byte(`{"credentials":[{"name":"github","kind":"github-token","token":"a"}]}`))
	f.Add([]byte(`{"credentials":[{"name":"github","kind":"github-token","token":""}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := takeCredentials(data)
		if err != nil {
			if len(got.brokered) != 0 || len(got.env) != 0 || leaks([]byte(err.Error())) {
				t.Fatal("a refused credentials answer exposed a token")
			}

			return
		}

		if len(got.brokered) > 32 {
			t.Fatal("the client accepted too many credentials")
		}

		for _, cred := range got.brokered {
			token := cred.Token.Reveal()
			if cred.Name == "" || token == "" {
				t.Fatal("the client accepted an incomplete credentials answer")
			}
		}
	})
}

// Safety: the supervisor sets no variable from an answer whose placeholder could
// overwrite one of afakt's, or isn't the plain text of a token.
func TestRefusedPlaceholderAnswers(t *testing.T) {
	t.Parallel()

	const entry = `{"name":"github","kind":"github-token","token":"a","placeholder":`

	for name, placeholders := range map[string][]string{
		"no name":          {`{"envNames":[],"value":"a"}`},
		"afakt's variable": {`{"envNames":["SSL_CERT_FILE"],"value":"a"}`},
		"a second '='":     {`{"envNames":["GH_TOKEN"],"value":"a=b"}`},
		"the same twice": {
			`{"envNames":["GH_TOKEN"],"value":"a"}`, `{"envNames":["GH_TOKEN"],"value":"b"}`,
		},
	} {
		entries := make([]string, 0, len(placeholders))
		for _, placeholder := range placeholders {
			entries = append(entries, entry+placeholder+`}`)
		}

		got, err := takeCredentials([]byte(`{"credentials":[` + strings.Join(entries, ",") + `]}`))
		if !errors.Is(err, errCredentialAnswer) || len(got.env) != 0 || len(got.brokered) != 0 {
			t.Errorf("%s: got %v, %v", name, got.env, err)
		}
	}
}

func refuseOrSendCredentials(writer http.ResponseWriter, request *http.Request, status int) {
	if request.Method != http.MethodGet || request.URL.RawQuery != "" ||
		request.Header.Get("Authorization") != "Bearer "+workloadapitest.Token {
		writer.WriteHeader(http.StatusBadRequest)

		return
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(status)
	_, _ = fmt.Fprintf(
		writer,
		`{"credentials":[{"name":"github","kind":"github-token","token":%q,`+
			`"placeholder":{"envNames":["GH_TOKEN","GITHUB_TOKEN"],"value":"ghp_fixture"}}]}`,
		testToken,
	)
}

func verifyTrust(t *testing.T, create workloads.GuestContainer) {
	t.Helper()

	ca := x509.NewCertPool()
	if !ca.AppendCertsFromPEM([]byte(create.CACertificate)) ||
		!slices.Contains(create.Names, egress.ModelName) {
		t.Fatal("the guest did not receive the model name and proxy authority")
	}

	for _, entry := range []string{
		"ANTHROPIC_BASE_URL=https://llm.afakt.internal", "CLAUDE_CODE_OAUTH_TOKEN=placeholder",
		"NODE_EXTRA_CA_CERTS=/.afakt/ca/afakt.pem", "CURL_CA_BUNDLE=/.afakt/ca/bundle.pem",
		"SSL_CERT_FILE=/.afakt/ca/bundle.pem", "GIT_SSL_CAINFO=/.afakt/ca/bundle.pem",
		"GH_TOKEN=ghp_fixture", "GITHUB_TOKEN=ghp_fixture",
	} {
		if !slices.Contains(create.Env, entry) {
			t.Errorf("the guest is missing %s", entry)
		}
	}

	if leaks(fmt.Append(nil, create)) {
		t.Fatal("the guest's container definition exposed a token")
	}
}
