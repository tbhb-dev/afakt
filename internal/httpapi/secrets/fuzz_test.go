// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/testutil/apitest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
	sdk "go.tbhb.dev/afakt/sdk/go"
	client "go.tbhb.dev/afakt/sdk/go/secrets"
)

// send sends the text of a body as a new secret, and returns the answer's body. It fails
// the test on a failure of the server.
func send(t *testing.T, api *client.ClientWithResponses, query, body string) []byte {
	t.Helper()

	answer, err := api.CreateSecretWithBodyWithResponse(t.Context(), nil, "application/json",
		strings.NewReader(body), func(_ context.Context, request *http.Request) error {
			request.URL.RawQuery = query

			return nil
		})

	refused, isRefusal := errors.AsType[*sdk.Error](err)
	if !isRefusal {
		return must(answer, err).Body
	}

	if refused.Status >= http.StatusInternalServerError {
		t.Fatalf("%q: %s", body, refused.Body)
	}

	return refused.Body
}

// sentToken is the token in a body, if it's long enough to be no word of an answer.
func sentToken(body string) (string, bool) {
	var sent struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}

	err := json.Unmarshal([]byte(body), &sent)

	return sent.Data.Token, err == nil && len(sent.Data.Token) >= 24
}

// Safety: whatever the body of a new secret is, the server stores it or refuses it,
// without a failure of its own, and neither the answer nor the log has its token.
func FuzzCreateSecret(f *testing.F) {
	for _, test := range append(invalidBodies(), refusedByTheModule()...) {
		f.Add(test.query == dryRun, test.body)
	}

	f.Add(false, newSecret(work, "github-token", tokenData(githubToken)))
	f.Add(true, `{"name":"work","type":"github-token"}`)

	var options httpserver.Options

	log := new(apitest.Log)
	started := module(f, log.Logger(), sqlitetest.Path(f))
	api := serve(f, log, started.Facade(), options)

	f.Fuzz(func(t *testing.T, dry bool, body string) {
		query := ""
		if dry {
			query = dryRun
		}

		answered := send(t, api, query, body)

		token, long := sentToken(body)
		if long && (bytes.Contains(answered, []byte(token)) ||
			strings.Contains(log.String(), token)) {
			t.Fatalf("the token left the server: %s", answered)
		}
	})
}
