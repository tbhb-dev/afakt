// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/sdk/go/workload"
)

const (
	madeUpToken   = "made-up-token"
	madeUpRequest = "made-up-certificate-request"
)

// A token and a certificate request print as [secret] in each format, and JSON keeps
// them, so that they arrive.
func TestTokensPrintAsSecret(t *testing.T) {
	t.Parallel()

	request := workload.TokenRequest{
		Audiences:          &[]workload.Audience{workload.AudienceLlm},
		CertificateRequest: new(workload.CertificateRequest(madeUpRequest)),
	}
	token := workload.IssuedToken{
		Audience: workload.AudienceLlm, Token: madeUpToken, ExpiresInSeconds: 300,
	}
	answer := workload.TokenAnswer{
		Certificate: nil, Tokens: []workload.IssuedToken{token}, TrustBundle: nil,
	}

	var response workload.IssueWorkloadTokensResponse

	response.Body, response.JSON200 = []byte(madeUpToken), &answer

	for name, value := range map[string]any{
		"the token": token.Token, "the certificate request": *request.CertificateRequest,
		"an issued token": token, "an answer": answer, "a request": request,
		"a response": response,
	} {
		var logged bytes.Buffer

		slog.New(slog.NewTextHandler(&logged, nil)).Info("value", "value", value)
		slog.New(slog.NewJSONHandler(&logged, nil)).Info("value", "value", value)

		printed := fmt.Sprintf("%v %+v %#v", value, value, value)

		for _, got := range []string{printed, logged.String()} {
			if strings.Contains(got, madeUpToken) || strings.Contains(got, madeUpRequest) {
				t.Errorf("%s: a secret in %q", name, got)
			}
		}
	}

	for _, value := range []fmt.Stringer{token.Token, *request.CertificateRequest} {
		if got := fmt.Sprintf(
			"%s %q %v",
			value,
			value,
			value,
		); strings.Count(
			got,
			"[secret]",
		) != 3 {
			t.Errorf("got %s", got)
		}
	}

	for want, value := range map[string]any{madeUpToken: answer, madeUpRequest: request} {
		sent, err := json.Marshal(value)
		if err != nil || !strings.Contains(string(sent), want) {
			t.Errorf("JSON without %s: %s %v", want, sent, err)
		}
	}
}
