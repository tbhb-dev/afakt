// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"errors"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// imageRefusal answers a workload that the server makes from no image: it names the image,
// and says what to do.
func imageRefusal(refused *workloads.RefusedImageError) error {
	const store = "afakt-next secret create github-packages-token NAME"

	image, status := refused.Image, http.StatusUnprocessableEntity

	var code, detail string

	processors, mismatch := errors.AsType[*workloads.ProcessorError](refused)

	switch {
	case mismatch:
		code = "ImageProcessorMismatch"
		detail = image + " has no build for the processor of any worker: " + processors.Error() +
			". Use an image with a build for the workers' processor"
	case errors.Is(refused, workloads.ErrNoImageToken):
		code = "ImageTokenMissing"
		detail = "the server has no usable GitHub packages token to download " + image +
			". Store one with " + store
	case errors.Is(refused, workloads.ErrImageRefused):
		code = "ImageTokenRefused"
		detail = "the registry refuses the server's GitHub packages token for " + image +
			". Store a token that can read the package with " + store
	case errors.Is(refused, workloads.ErrImageNotFound):
		code = "ImageNotFound"
		detail = "the registry doesn't have " + image + ". Give the digest of a published image"
	case errors.Is(refused, workloads.ErrImageUnreachable):
		status, code = http.StatusBadGateway, "ImagePullFailed"
		detail = "the server doesn't have " + image + " and can't reach the registry. " +
			"create needs a connection to download it: try again once the server can reach it"
	default:
		status, code = http.StatusBadGateway, "ImagePullFailed"
		detail = "the server can't download " + image

		cause, known := errors.AsType[*workloads.ImageError](refused)
		if known && cause.Reason != "" {
			detail += ": " + cause.Reason
		}

		detail += ". See the server's log, and try again"
	}

	return problemdetails.New(status, code, detail)
}
