// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerapi_test

import (
	"errors"
	"io"
	"net/http"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

func TestInput(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		status      int
		media, body string
		want        error
	}{
		"whole":   {http.StatusOK, "application/octet-stream", "a prompt", nil},
		"not its": {http.StatusConflict, "", `{"code":"InputNotAccepted"}`, workloads.ErrInputRefused},
		"damaged": {http.StatusGone, "", `{"code":"ContentDamaged"}`, workloads.ErrContentDamaged},
	} {
		client := serving(t, func(writer http.ResponseWriter, req *http.Request) {
			checkRoute(t, req, http.MethodGet, "/v1/workload-instances/one/input")

			if req.URL.RawQuery != "id=worker&reservation=5&run=2" {
				t.Errorf("query = %s", req.URL.RawQuery)
			}

			media := test.media
			if media == "" {
				media = "application/problem+json"
			}

			writer.Header().Set("Content-Type", media)
			writer.WriteHeader(test.status)
			_, _ = io.WriteString(writer, test.body)
		})

		data, err := client.Input(t.Context(), testClaim())
		if !errors.Is(err, test.want) || test.want == nil && string(data) != test.body {
			t.Errorf("%s: got %q, %v", name, data, err)
		}
	}
}
