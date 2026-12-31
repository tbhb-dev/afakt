// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	workloadapi "go.tbhb.dev/afakt/internal/httpapi/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const inputDigest = "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

// storeOnly is the module for a test that only stores inputs.
type storeOnly struct {
	workloadapi.Workloads

	err error
}

func (s storeOnly) StoreInput(
	_ context.Context, size int64, digest string, body io.Reader,
) (workloads.ContentRef, error) {
	data, err := io.ReadAll(body)
	if err != nil || s.err != nil {
		return workloads.ContentRef{}, s.err
	}

	return workloads.ContentRef{
		ID: "workload_content_01kc000000e008000000000001", Size: size,
		Digest: digest + strings.Repeat("!", len(data)-int(size)),
	}, nil
}

func TestCreateWorkloadInput(t *testing.T) {
	t.Parallel()

	good := "?size=3&digest=" + inputDigest

	for name, test := range map[string]struct {
		query, want string
		status      int
		err         error
	}{
		"stored":    {good, `"size":3`, http.StatusCreated, nil},
		"no size":   {"?size=x&digest=" + inputDigest, invalidRequest, http.StatusBadRequest, nil},
		"negative":  {"?size=-1&digest=" + inputDigest, invalidRequest, http.StatusBadRequest, nil},
		"no digest": {"?size=3&digest=sha256:no", invalidRequest, http.StatusBadRequest, nil},
		"too large": {good, "ContentTooLarge", http.StatusRequestEntityTooLarge, workloads.ErrContentTooLarge},
		"length":    {good, "ContentSizeMismatch", http.StatusBadRequest, workloads.ErrContentSize},
		"digest":    {good, "ContentDigestMismatch", http.StatusBadRequest, workloads.ErrContentDigest},
		"busy":      {good, "ContentWritesBusy", http.StatusTooManyRequests, workloads.ErrContentBusy},
		"full":      {good, "ContentStoreFull", http.StatusInsufficientStorage, workloads.ErrContentStoreFull},
		"refers":    {good, "ContentNotAvailable", http.StatusUnprocessableEntity, workloads.ErrContentNotAvailable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handler, err := workloadapi.New(workloadapi.Deps{
				Log:       slog.New(slog.DiscardHandler),
				Workloads: storeOnly{Workloads: nil, err: test.err},
			})
			if err != nil || handler == nil {
				t.Fatalf("make workload handler: %v", err)

				return
			}

			mux := http.NewServeMux()
			handler.RegisterHTTP(mux)

			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
				"/api/v1/workloads/inputs"+test.query, strings.NewReader("abc"))
			request.Header.Set("Content-Type", "application/octet-stream")

			recorder := httptest.NewRecorder()
			mux.ServeHTTP(recorder, request)

			if recorder.Code != test.status ||
				!strings.Contains(recorder.Body.String(), test.want) {
				t.Errorf("status %d, body %q", recorder.Code, recorder.Body.String())
			}
		})
	}
}
