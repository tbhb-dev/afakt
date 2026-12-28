// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	postPull  = "POST /api/v1/image-pulls"
	goodDig   = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	pullBody  = `{"reference":"latest"}`
	pullQuery = "X-Amz-Signature=deadbeef"
	vendorMsg = "vendor-response-body-44a1"
)

func startPulls(
	t *testing.T, network string, uid int, pull func(context.Context, string) (string, error),
) *server {
	t.Helper()

	return serve(t, network, func(ctx context.Context, mux *http.ServeMux, log *slog.Logger) error {
		routes := http.NewServeMux()

		mux.HandleFunc("/", func(writer http.ResponseWriter, request *http.Request) {
			switch request.URL.RawQuery {
			case "no-deadline":
				writer, request.URL.RawQuery = struct{ http.ResponseWriter }{writer}, ""
			case "no-peer":
				request, request.URL.RawQuery = request.WithContext(ctx), ""
			}

			routes.ServeHTTP(writer, request)
		})

		return httpapi.RegisterImagePulls(ctx, routes, log, pull, uid)
	})
}

func TestImagePullAnswers(t *testing.T) {
	t.Parallel()

	token := "ghp_" + strings.Repeat("A", 36)
	sensitive := []string{token, encode(token), encode("tbhb-agent:" + token), pullQuery, vendorMsg}
	leaked := fmt.Errorf("%w: %s", errStorage, strings.Join(sensitive, " "))

	var (
		fails error
		calls int
		shown strings.Builder
	)

	checker, err := wirecheck.New(serverv1.Schemas)
	requireOK(t, err)

	srv := startPulls(t, "unix", os.Geteuid(), func(context.Context, string) (string, error) {
		calls++

		return goodDig, fails
	})

	check := func(target, body string, err error, status, wantCalls int, want ...string) {
		t.Helper()

		fails, calls = err, 0
		got, header, text := send(srv.dial(t), target, len(body), body)
		shown.WriteString(text)

		if got != status || calls != wantCalls ||
			header.Get("Cache-Control") != noStore || !holds(text, want...) {
			t.Errorf("%s %s: got %d %s (%d calls), want %d %v",
				target, body, got, text, calls, status, want)
		}

		checkAnswer(t, checker, "ImagePull", got, strings.TrimSuffix(text, "<nil>"))
	}

	check(postPull, pullBody, nil, 200, 1, `"digest":"`+goodDig+`"`)
	check(postPull, `{"reference":"`+goodDig+`"}`, nil, 200, 1, goodDig)
	checkPullFailures(check, leaked)
	requireOK(t, srv.stop())

	logs := srv.logs.String()
	if !strings.Contains(logs, "the disk is full") {
		t.Errorf("log lacks ImageError reason: %s", logs)
	}

	all := shown.String() + logs
	for _, needle := range sensitive {
		if strings.Contains(all, needle) {
			t.Errorf("leaked %q in %s", needle, all)
		}
	}
}

func checkPullFailures(check func(string, string, error, int, int, ...string), leaked error) {
	for _, bad := range []string{
		`{"reference":"ghcr.io/tbhb-dev/other:latest"}`, `{"reference":"other/image"}`,
		`{"reference":"latest:1"}`, `{"reference":"latest@` + goodDig + `"}`,
		`{"reference":"sha256:AAAA"}`, `{"reference":"` + strings.Repeat("a", 129) + `"}`,
		`{"reference":""}`, `{"reference":"latest","image":"other"}`, `{}`,
	} {
		check(postPull, bad, nil, 400, 0, invalid)
	}

	check(postPull+"?image=other", pullBody, nil, 400, 0, invalid)
	check(postPull+"?no-peer", pullBody, nil, 403, 0, notAllowed)
	check(postPull+"?no-deadline", pullBody, nil, 500, 0, internal)
	check(postPull, pullBody+strings.Repeat(" ", 64<<10), nil, 413, 0, "request-too-large")

	check(postPull, pullBody, secrets.ErrNoImageToken, 422, 1, "image-token-missing", "new name")
	check(postPull, pullBody, secret.ErrSecretStoreLocked, 503, 1, "secret-store-locked")
	check(postPull, pullBody, fmt.Errorf("store: %w", leaked), 500, 1, internal)
	check(postPull, pullBody, fmt.Errorf("%w: %w", workload.ErrImagePull, leaked),
		502, 1, "image-pull-failed")
	check(postPull, pullBody, &workload.ImageError{Kind: workload.ErrImageRefused, Reason: ""},
		502, 1, "image-token-refused", "new name")
	check(postPull, pullBody, &workload.ImageError{Kind: workload.ErrImageNotFound, Reason: ""},
		404, 1, "image-not-found", "tbhb-agent")
	check(postPull, pullBody, &workload.ImageError{Kind: workload.ErrImageUnsigned, Reason: ""},
		502, 1, "image-not-signed", "signature")
	check(postPull, pullBody,
		&workload.ImageError{Kind: workload.ErrImagePull, Reason: "the disk is full"},
		502, 1, "image-pull-failed", "server's log")
}

func TestImagePullRefusesOthers(t *testing.T) {
	t.Parallel()

	for _, srv := range []*server{
		startPulls(t, "tcp", os.Geteuid(), nil),
		startPulls(t, "unix", os.Geteuid()+1, nil),
	} {
		status, _, body := send(srv.dial(t), postPull, len(pullBody), pullBody)
		if status != http.StatusForbidden || !strings.Contains(body, notAllowed) {
			t.Errorf("%s: got %d %s", srv.network, status, body)
		}

		requireOK(t, srv.stop())
	}
}

func TestImagePullWaitsAndCancels(t *testing.T) {
	t.Parallel()

	srv := startPulls(t, "unix", os.Geteuid(), func(ctx context.Context, _ string) (string, error) {
		end, _ := ctx.Deadline()
		if left := time.Until(end); left < 29*time.Minute || left > 31*time.Minute {
			t.Errorf("deadline is %s away", left)
		}

		<-time.After(6 * time.Second)

		return goodDig, ctx.Err()
	})
	if status, _, body := send(srv.dial(t), postPull, len(pullBody), pullBody); status != 200 ||
		!strings.Contains(body, goodDig) {
		t.Errorf("wait: got %d %s", status, body)
	}

	requireOK(t, srv.stop())

	for _, leaves := range []bool{true, false} {
		conn, stopped, ended := net.Conn(nil), make(chan error, 1), make(chan error, 1)

		srv = startPulls(t, "unix", os.Geteuid(),
			func(ctx context.Context, _ string) (string, error) {
				if leaves {
					_ = conn.Close()
				} else {
					go func() { stopped <- srv.stop() }()
				}

				<-ctx.Done()

				ended <- ctx.Err()

				return "", ctx.Err()
			})
		conn = srv.dial(t)
		send(conn, postPull, len(pullBody), pullBody)

		if leaves {
			stopped <- srv.stop()
		}

		requireOK(t, <-stopped)

		err := <-ended
		if !errors.Is(err, context.Canceled) {
			t.Errorf("leaves=%t: got %v, want Canceled", leaves, err)
		}
	}
}
