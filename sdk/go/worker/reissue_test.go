// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/sdk/go/worker"
)

// The token of a reissue prints as [secret] in each format, and JSON keeps it, so
// that it arrives.
func TestReissuedTokenPrintsAsSecret(t *testing.T) {
	t.Parallel()

	const madeUp = "made-up-token"

	answer := worker.ReissueAnswer{
		Token: madeUp, ExpiresInSeconds: 900, TrustBundle: nil, WorkloadAPIOrigin: "https://w",
	}

	var response worker.ReissueWorkloadInstanceTokenResponse

	response.Body, response.JSON200 = []byte(madeUp), &answer

	for name, value := range map[string]any{
		"the token": answer.Token, "the answer": answer, "the response": response,
	} {
		var logged bytes.Buffer

		slog.New(slog.NewTextHandler(&logged, nil)).Info("value", "value", value)
		slog.New(slog.NewJSONHandler(&logged, nil)).Info("value", "value", value)

		printed := fmt.Sprintf("%v %+v %#v", value, value, value)

		for _, got := range []string{printed, logged.String()} {
			if strings.Contains(got, madeUp) {
				t.Errorf("%s: a token in %q", name, got)
			}
		}
	}

	sent, err := json.Marshal(answer)
	if err != nil || !strings.Contains(string(sent), madeUp) {
		t.Errorf("JSON without the token: %s %v", sent, err)
	}
}
