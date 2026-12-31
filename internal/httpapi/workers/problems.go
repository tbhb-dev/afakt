// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers

import (
	"context"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/apiroute"
)

const (
	invalid = "InvalidRequest"
	// hasWorkloadsCode and hasWorkloadsDetail answer a removal that the server refuses,
	// with the workloads beside them.
	hasWorkloadsCode   = "WorkerHasWorkloads"
	hasWorkloadsDetail = "the server still has workloads on this worker, so it removed nothing"
)

// known is how the API answers the module's errors. The first match counts.
func known() []apiroute.Known {
	return []apiroute.Known{
		apiroute.On(workloads.ErrWorkerNotFound, http.StatusNotFound, "WorkerNotFound",
			"no such worker"),
		apiroute.On(workloads.ErrStale, http.StatusPreconditionFailed, "RevisionMismatch",
			"the worker changed or was replaced, so read it again"),
		apiroute.On(workloads.ErrInvalidLabel, http.StatusBadRequest, invalid,
			"a label has a key such as network and a value of letters, digits, _, . and -, "+
				"and os, architecture and hypervisor belong to the worker"),
		apiroute.On(workloads.ErrNoLabel, http.StatusBadRequest, invalid,
			"the worker lacks a label that the request replaces or removes"),
		apiroute.On(workloads.ErrTooManyLabels, http.StatusBadRequest, invalid,
			"a worker has 64 labels from people at most"),
		apiroute.On(context.Canceled, http.StatusServiceUnavailable, apiroute.Cancelled,
			"the request was cancelled"),
		apiroute.On(context.DeadlineExceeded, http.StatusGatewayTimeout, "Timeout",
			"this took too long"),
	}
}

// refused is the problem of an error that a check found, before the generated code reads
// the request.
func refused(err error) error {
	problem := apiroute.Find(known(), err)
	if problem == nil {
		return err
	}

	return problem
}

// fail answers the error of a method.
func (h *Handler) fail(writer http.ResponseWriter, request *http.Request, err error) {
	apiroute.Respond(h.problems, writer, request, apiroute.Find(known(), err), err)
}
