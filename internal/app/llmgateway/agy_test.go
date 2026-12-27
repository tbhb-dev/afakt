// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/domain/llm"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	agyAPIHost  = "daily-cloudcode-pa.googleapis.com"
	agyInfoHost = "www.googleapis.com"
	agyInfoPath = "/oauth2/v2/userinfo"
	agyName     = "agy:" + profileName
	agyAccess   = "made-up-access-marker"
	agyRefresh  = "made-up-refresh-marker"
)

func agyJSON(access, refresh string, expiry time.Time) string {
	return fmt.Sprintf(`{"token":{"access_token":%q,"refresh_token":%q,"expiry":%q},`+
		`"unified":true}`, access, refresh, expiry.UTC().Format(time.RFC3339Nano))
}

func agyBack(t *testing.T, value string) *backing {
	t.Helper()

	back, key := newBacking(t), port.SecretKey("d1", secretID, 1)
	back.kind = secret.AgyLogin

	err := errors.Join(back.Delete(t.Context(), key), back.Put(t.Context(), key, []byte(value)))
	if err != nil {
		t.Fatal(err)
	}

	return back
}

func TestGatewayAgyHostSelection(t *testing.T) {
	t.Parallel()

	back := agyBack(t, agyJSON(agyAccess, agyRefresh, time.Now().Add(time.Hour)))
	targets := []string{
		agyInfoPath, agyInfoPath + "?alt=json", agyInfoPath + "?",
		"/v1internal:streamGenerateContent?alt=sse", agyInfoPath + "/extra", agyInfoPath + "/",
		agyInfoPath + "2", agyInfoPath + "/../../../compute/v1/projects",
		agyInfoPath + "/%2e%2e/%2e%2e/compute/v1/projects",
		agyInfoPath + "%2F..%2F..%2Fcompute%2Fv1%2Fprojects", "/oauth2%2Fv2%2Fuserinfo",
		"//oauth2/v2/userinfo", "/oauth2//v2/userinfo", "/oauth2/v2/UserInfo",
		"/OAUTH2/V2/USERINFO",
	}

	for index, target := range targets {
		want, gotHost, gotAuth := agyAPIHost, "", ""
		if index < 3 {
			want = agyInfoHost
		}

		upstream := scoped(func(
			ctx context.Context, scope llm.ModelScope, req llm.ModelRequest,
		) (llm.ModelResponse, io.ReadCloser, error) {
			gotHost, gotAuth = scope.Host, req.Header[1].Value

			return full(ctx, req)
		})
		req := inner("GET", target, credential, "")
		_, body, line := back.ask(t, upstream, agyName, req, "200|||")

		if gotHost != want || gotAuth != "Bearer "+agyAccess ||
			strings.Contains(body+line, agyRefresh) {
			t.Errorf("%s: host=%q auth=%q want=%q", target, gotHost, gotAuth, want)
		}
	}
}

// The userinfo path picks a Google host for agy alone. Another provider's token on it
// would reach Google.
func TestGatewayUserInfoPathOfOtherProviders(t *testing.T) {
	t.Parallel()

	for name, item := range map[string]struct {
		back *backing
		host string
	}{
		named:     {newBacking(t), "api.anthropic.com"},
		codexName: {codexBacking(t, authFile), "chatgpt.com"},
	} {
		sent := ""
		upstream := scoped(func(
			ctx context.Context, scope llm.ModelScope, req llm.ModelRequest,
		) (llm.ModelResponse, io.ReadCloser, error) {
			sent = scope.Host

			return full(ctx, req)
		})
		item.back.ask(t, upstream, name, inner("GET", agyInfoPath, credential, ""), "200|||")

		if sent != item.host {
			t.Errorf("%s: sent to %q, want %q", name, sent, item.host)
		}
	}
}

func TestGatewayAgyRefusals(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{
		"canary", `{"token":{"access_token":"canary","refresh_token":"r"},"unified":true}`,
		`{"token":{"access_token":"a b","refresh_token":"canary","expiry":"2099-01-01T00:00:00Z"},` +
			`"unified":true}`,
		// A whole sign-in without the mark: its token is never sent.
		`{"token":{"access_token":"canary","refresh_token":"r","expiry":"2099-01-01T00:00:00Z"}}`,
	} {
		_, body, line := agyBack(t, raw).ask(t, nil, agyName, post(credential, ""), rotate)
		if strings.Contains(body+line, "canary") {
			t.Errorf("%s leaked", raw)
		}
	}

	back := agyBack(t, agyJSON(agyAccess, agyRefresh, time.Now().Add(time.Hour)))
	deny := scoped(func(
		ctx context.Context, _ llm.ModelScope, req llm.ModelRequest,
	) (llm.ModelResponse, io.ReadCloser, error) {
		got, body, err := full(ctx, req)
		got.Status = http.StatusUnauthorized

		return got, body, err
	})
	_, _, line := back.ask(t, deny, agyName, inner("GET", agyInfoPath, credential, ""), "401|||")
	lookup := llmprofile.Lookup{
		ID: "", Ref: llmprofile.Ref{Provider: llmprofile.Agy, Name: profileName},
	}
	view, err := back.profiles.Get(t.Context(), project, lookup)

	if err != nil || view.Reason != llmprofile.ReasonSecretRefused ||
		!strings.Contains(line, "reason=secret-refused") {
		t.Errorf("401: %+v %v %q", view, err, line)
	}
}

func (b *backing) Refresh(context.Context, string, uint64) error {
	if !b.stallOnRenewal {
		return errDatabase
	}

	time.Sleep(45 * time.Second)

	b.stallProfile = true

	return nil
}

func TestGatewayAgyExpiry(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		for _, item := range []struct {
			offset      time.Duration
			slow        bool
			code, calls int
		}{
			{time.Minute, false, 200, 1},
			{0, false, 403, 0},
			{-time.Second, false, 403, 0},
			{10 * time.Second, true, 403, 0},
		} {
			value := agyJSON(agyAccess, agyRefresh, time.Now().Add(item.offset))
			back, calls := agyBack(t, value), 0

			var logs bytes.Buffer

			upstream := provider(func(
				ctx context.Context, req llm.ModelRequest,
			) (llm.ModelResponse, io.ReadCloser, error) {
				calls++

				return full(ctx, req)
			})
			log := slog.New(slog.NewTextHandler(&logs, nil))
			back.stallOnRenewal = item.offset < 0
			gateway := llmgateway.NewGateway(back.profiles,
				llmgateway.NewForwarder(upstream, log, ignoreTimeout), project, back.Refresh)
			reader, writer := io.Pipe()

			go func() {
				_, _ = io.WriteString(writer, post(credential+lengthOfTwo, "{"))

				if item.slow {
					time.Sleep(item.offset + time.Second)
				}

				_, _ = io.WriteString(writer, "}")
				_ = writer.Close()
			}()

			rec := httptest.NewRecorder()
			start := time.Now()

			gateway.Serve(t.Context(), rec, reader, "workload", agyName)

			code := rec.Header().Get("Afakt-Llm-Gateway-Error")
			bad := item.offset < 0 && time.Since(start) != time.Minute ||
				item.code == 403 && code != "sign-in-not-renewed"

			if rec.Code != item.code || calls != item.calls || bad ||
				strings.Contains(rec.Body.String()+logs.String(), agyRefresh) {
				t.Errorf("%+v: %d calls=%d", item, rec.Code, calls)
			}
		}
	})
}
