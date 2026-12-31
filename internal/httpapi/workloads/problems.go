// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"context"
	"errors"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

const (
	// imageField names the image of a create in a problem.
	imageField = "containers[0].image"
	// allowPrivateField names the private targets of a create in a problem.
	allowPrivateField = "allowPrivate"
)

// errRecord means that a stored record can't be read. The decoder's own error
// could quote a command or the name of a secret.
var errRecord = errors.New("a stored workload record can't be read")

func invalidPage() error {
	return problemdetails.New(
		http.StatusBadRequest,
		"InvalidRequest",
		workloads.ErrInvalidWorkloadPage.Error(),
	)
}

func invalid() error {
	return problemdetails.New(http.StatusBadRequest, "InvalidRequest",
		"the request isn't valid")
}

// badField answers an error that one field of a create is to blame for, or nil.
func badField(err error) error {
	if unresolved, ok := errors.AsType[*workloads.ImageUnresolvedError](err); ok {
		return problemdetails.New(http.StatusUnprocessableEntity, "ImageNotResolved",
			unresolved.Error(), problemdetails.Field{Name: imageField, Detail: unresolved.Reason})
	}

	if errors.Is(err, workloads.ErrImageReference) {
		return problemdetails.New(http.StatusBadRequest, "InvalidRequest", err.Error(),
			problemdetails.Field{Name: imageField, Detail: "can't be read"})
	}

	if errors.Is(err, workloads.ErrPrivateTarget) {
		return problemdetails.New(http.StatusBadRequest, "InvalidRequest",
			allowPrivateField+" "+err.Error(),
			problemdetails.Field{Name: allowPrivateField, Detail: "isn't such a target"})
	}

	return nil
}

// failure answers an error of the module. An error without an answer here is a
// failure of the server.
func failure(err error) error {
	problem := badField(err)
	if problem != nil {
		return problem
	}

	for _, known := range []struct {
		err          error
		status       int
		code, detail string
	}{
		{workloads.ErrInvalidWorkload, http.StatusBadRequest, "InvalidRequest", err.Error()},
		{workloads.ErrWorkloadNotFound, http.StatusNotFound, "NotFound", "no such workload or instance"},
		{workloads.ErrWorkloadNameInUse, http.StatusConflict, "NameInUse", "the name is in use"},
		{
			workloads.ErrContentNotAvailable, http.StatusUnprocessableEntity,
			"ContentNotAvailable", "no stored input has the ID, size and digest of stdinContent",
		},
		{
			workloads.ErrContentTooLarge, http.StatusRequestEntityTooLarge,
			"ContentTooLarge", "an input has at most 8 MiB",
		},
		{
			workloads.ErrContentSize, http.StatusBadRequest,
			"ContentSizeMismatch", "the body doesn't have that length",
		},
		{
			workloads.ErrContentDigest, http.StatusBadRequest,
			"ContentDigestMismatch", "the body doesn't have that digest",
		},
		{
			workloads.ErrContentBusy, http.StatusTooManyRequests,
			"ContentWritesBusy", "the server is storing other inputs, so try again",
		},
		{
			workloads.ErrContentStoreFull, http.StatusInsufficientStorage,
			"ContentStoreFull", "the content store has no room",
		},
		{
			workloads.ErrOutputOffset, http.StatusRequestedRangeNotSatisfiable,
			"OutputOffsetPastEnd", "the offset is past what's stored",
		},
		{
			workloads.ErrContentDamaged, http.StatusInternalServerError, "ContentDamaged",
			"a part of the output is damaged or gone",
		},
		{
			workloads.ErrContentStoreUnavailable, http.StatusServiceUnavailable,
			"ContentStoreUnavailable", "the content store can't be reached",
		},
		{context.Canceled, http.StatusServiceUnavailable, "Cancelled", "the request was cancelled"},
		{context.DeadlineExceeded, http.StatusGatewayTimeout, "Timeout", "it took too long"},
	} {
		if errors.Is(err, known.err) {
			return problemdetails.New(known.status, known.code, known.detail)
		}
	}

	return err
}
