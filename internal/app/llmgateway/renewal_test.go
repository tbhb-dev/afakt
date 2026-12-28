// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/llm"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// codexVendor answers each renewal after 30 seconds, with renewed or with err.
type codexVendor struct {
	secrets.Provider

	calls   atomic.Int32
	renewed string
	err     error
}

func (v *codexVendor) Refresh(
	context.Context, string, port.SecretValue,
) (port.SecretResult, error) {
	v.calls.Add(1)
	time.Sleep(30 * time.Second)

	var result port.SecretResult

	result.Value = port.NewSecretValue([]byte(v.renewed))

	return result, v.err
}

type noHomes struct{}

func (noHomes) Make() (string, error) { return "home", nil }
func (noHomes) Remove(string) error   { return nil }

// codexEnding returns an auth.json and its access token, which ends after left.
func codexEnding(left time.Duration) (string, string) {
	claims := fmt.Appendf(nil, `{"exp":%d}`, time.Now().Add(left).Unix())
	token := "e30." + base64.RawURLEncoding.EncodeToString(claims) + ".made-up"

	return strings.Replace(authFile, access, token, 1), token
}

// renewalCase is one saved sign-in and what requests with it get.
type renewalCase struct {
	left     time.Duration // Of the saved access token.
	requests int32
	err      error // Of the renewal.
	renewals int32
	sends    string // The token: the new one, the saved one, or none.
}

const newToken, savedToken = "new", "saved"

// Requests with a Codex sign-in that's due share one renewal, also after its access token
// has ended. After a failed one, the old token goes out only while it's still valid.
func TestGatewayCodexRenewal(t *testing.T) {
	t.Parallel()

	failed := &secret.Error{Code: secret.ToolFailed, Detail: ""}

	for _, test := range []renewalCase{
		{-14 * 24 * time.Hour, 50, nil, 1, newToken},
		{2 * time.Minute, 1, failed, 1, savedToken},
		{10 * time.Second, 1, failed, 1, ""}, // It ends during the renewal.
		{24 * time.Hour, 1, nil, 0, savedToken},
	} {
		synctest.Test(t, test.check)
	}
}

func (test renewalCase) check(t *testing.T) {
	t.Helper()

	saved, old := codexEnding(test.left)
	renewed, fresh := codexEnding(240 * time.Hour)
	back := codexBacking(t, saved)

	var vendor codexVendor

	vendor.renewed, vendor.err = renewed, test.err
	providers := make(map[secret.Type]secrets.Provider)
	providers[secret.CodexLogin] = &vendor
	creator := secrets.NewCreator(back.service, providers, noHomes{}, nil)
	want := map[string]string{newToken: fresh, savedToken: old}[test.sends]

	var sent, wanted atomic.Int32

	upstream := provider(func(
		ctx context.Context, request llm.ModelRequest,
	) (llm.ModelResponse, io.ReadCloser, error) {
		sent.Add(1)

		if request.Header[1].Value == "Bearer "+want {
			wanted.Add(1)
		}

		return full(ctx, request)
	})
	forwarder := llmgateway.NewForwarder(upstream, slog.New(slog.DiscardHandler), ignoreTimeout)
	gateway := llmgateway.NewGateway(back.profiles, forwarder, project, creator.Refresh)

	var group sync.WaitGroup

	for range test.requests {
		group.Go(func() {
			answer := httptest.NewRecorder()
			message := strings.NewReader(post(credential, ""))
			gateway.Serve(t.Context(), answer, message, "workload", codexName)

			code := answer.Header().Get("Afakt-Llm-Gateway-Error")
			if (test.sends == "") != (code == "sign-in-not-renewed") {
				t.Errorf("%+v: %d %q", test, answer.Code, code)
			}
		})
	}

	group.Wait()

	requests := test.requests
	if test.sends == "" {
		requests = 0
	}

	if vendor.calls.Load() != test.renewals || sent.Load() != requests ||
		wanted.Load() != requests {
		t.Errorf("%+v: %d renewals, %d sent, %d with that token",
			test, vendor.calls.Load(), sent.Load(), wanted.Load())
	}
}
