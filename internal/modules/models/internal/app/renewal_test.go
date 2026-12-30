// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/domain/secret"
	llm "go.tbhb.dev/afakt/internal/modules/models"
	llmgateway "go.tbhb.dev/afakt/internal/modules/models/internal/app"
)

const newToken, oldToken = "new", "old"

// codexEnding returns an auth.json and its access token, which ends after left.
func codexEnding(left time.Duration) (string, string) {
	claims := fmt.Appendf(nil, `{"exp":%d}`, time.Now().Add(left).Unix())
	token := "e30." + base64.RawURLEncoding.EncodeToString(claims) + ".made-up"

	return strings.Replace(authFile, access, token, 1), token
}

// A Codex sign-in that's due gets renewed before the request goes out, also after its
// access token has ended. After a failed renewal, the old token goes out only while it's
// still valid.
func TestGatewayCodexRenewal(t *testing.T) {
	t.Parallel()

	for _, test := range []renewalCase{
		{-14 * 24 * time.Hour, nil, 1, newToken},
		{2 * time.Minute, errDatabase, 1, oldToken},
		{10 * time.Second, errDatabase, 1, ""}, // It ends during the renewal.
		{24 * time.Hour, nil, 0, oldToken},
	} {
		synctest.Test(t, test.check)
	}
}

// renewalCase is one saved sign-in and what a request with it gets.
type renewalCase struct {
	left     time.Duration // Of the saved access token.
	err      error         // Of the renewal.
	renewals int
	sends    string // The token: the new one, the old one, or none.
}

func (test renewalCase) check(t *testing.T) {
	t.Helper()

	saved, old := codexEnding(test.left)
	renewed, fresh := codexEnding(240 * time.Hour)
	back, renewals, sent := codexBacking(t, saved), 0, ""
	renew := func(ctx context.Context, secretID string, _ uint64) error {
		renewals++

		time.Sleep(30 * time.Second)

		if test.err != nil {
			return test.err
		}

		back.moved = 1
		_, err := back.Put(ctx, secret.Key("d1", secretID, 2), item(back.kind, renewed))

		return errors.Join(err)
	}
	upstream := provider(func(
		ctx context.Context, request llm.ModelRequest,
	) (llm.ModelResponse, io.ReadCloser, error) {
		sent = request.Header[1].Value

		return full(ctx, request)
	})
	forwarder := llmgateway.NewForwarder(upstream, slog.New(slog.DiscardHandler), ignoreTimeout)
	gateway := llmgateway.NewGateway(back.profiles, forwarder, project, renew)
	answer := httptest.NewRecorder()

	message := strings.NewReader(post(credential, ""))
	gateway.Serve(t.Context(), answer, message, "workload", codexName)

	want := map[string]string{newToken: "Bearer " + fresh, oldToken: "Bearer " + old}[test.sends]
	refused := answer.Header().Get("Afakt-Llm-Gateway-Error") == "sign-in-not-renewed"

	if renewals != test.renewals || sent != want || refused != (test.sends == "") {
		t.Errorf("%+v: %d renewals, refused %t, status %d", test, renewals, refused, answer.Code)
	}
}
