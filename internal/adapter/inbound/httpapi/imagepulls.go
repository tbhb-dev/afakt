// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/health"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	// A download of the private image can take up to 30 minutes.
	imagePullLimit = 30 * time.Minute
)

// RegisterImagePulls adds the route that downloads afakt's private image, for the same
// callers as RegisterSecrets. The end of ctx also ends a download.
func RegisterImagePulls(
	ctx context.Context, mux *http.ServeMux, log *slog.Logger,
	pull func(ctx context.Context, reference string) (digest string, err error), uid int,
) error {
	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		return fmt.Errorf("register image pulls: %w", err)
	}

	secretRoutes(mux, log, uid)("POST /api/v1/image-pulls", func(
		writer http.ResponseWriter, request *http.Request,
	) (int, any, error) {
		raw, err := readBody(writer, request, "", maxRequest)
		if err != nil {
			return 0, nil, err
		}

		asked, err := wirecheck.Decode[serverv1.NewImagePull](checker, "NewImagePull", raw)
		if err != nil {
			return 0, nil, errInvalidRequest
		}

		// The answer gets ServeListener's usual time once the download is over.
		err = http.NewResponseController(writer).
			SetWriteDeadline(time.Now().Add(imagePullLimit + health.Timeout))
		if err != nil {
			return 0, nil, &profileError{"extend the pull of the private image", "", err}
		}

		use, cancel := context.WithTimeout(request.Context(), imagePullLimit)
		defer cancel()
		defer context.AfterFunc(ctx, cancel)()

		//nolint:contextcheck // The request's context, which ctx also ends.
		digest, err := pull(use, asked.Reference)
		if err != nil {
			if _, safe := errors.AsType[*workload.ImageError](err); safe {
				return 0, nil, err
			}

			return 0, nil, &profileError{"pull the private image", "", err}
		}

		return http.StatusOK, serverv1.ImagePull{Digest: digest}, nil
	})

	return nil
}
