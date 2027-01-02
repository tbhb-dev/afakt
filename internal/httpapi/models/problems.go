// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package models

import (
	"context"
	"errors"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/apiroute"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const (
	unprocessable = http.StatusUnprocessableEntity
	unavailable   = http.StatusServiceUnavailable

	invalid  = "InvalidRequest"
	noSecret = "no such secret"
)

// profileError keeps the cause's text out of the log, because a store can put anything
// into it. The field is empty if no field of the request is to blame.
type profileError struct {
	failed, field string
	cause         error
}

func (e *profileError) Error() string { return e.failed + " (the cause may hold private data)" }
func (e *profileError) Unwrap() error { return e.cause }

// wrongField names the field of a new or changed profile that the module refused.
func wrongField(err error) string {
	switch {
	case errors.Is(err, models.ErrUnknownProvider):
		return "provider"
	case errors.Is(err, models.ErrInvalidName):
		return "name"
	case errors.Is(err, models.ErrSecretTypeMismatch), errors.Is(err, secrets.ErrNotFound):
		return secretIDField
	}

	return ""
}

// known is how the API answers the modules' errors. The first match counts, so a ref that
// isn't PROVIDER:NAME comes before what's wrong with its parts.
func known() []apiroute.Known {
	return []apiroute.Known{
		apiroute.On(
			models.ErrNotFound,
			http.StatusNotFound,
			"ProfileNotFound",
			"no such LLM profile",
		),
		apiroute.On(models.ErrInvalidID, http.StatusNotFound, "IDPrefixMismatch",
			"not an LLM profile's ID"),
		apiroute.On(
			models.ErrInvalidRef,
			http.StatusBadRequest,
			invalid,
			"a name is PROVIDER:NAME",
		),
		apiroute.On(models.ErrInvalidName, http.StatusBadRequest, invalid,
			"a name has 1 to 63 of a-z, 0-9, and hyphens, and starts with a letter"),
		apiroute.On(
			models.ErrExists,
			http.StatusConflict,
			"ProfileExists",
			"this LLM profile exists",
		),
		apiroute.On(models.ErrStale, http.StatusPreconditionFailed, "RevisionMismatch",
			"the LLM profile changed or was replaced, so view it again"),
		apiroute.On(
			models.ErrUnknownProvider,
			unprocessable,
			"UnknownProvider",
			"no such LLM provider",
		),
		apiroute.On(models.ErrSecretTypeMismatch, unprocessable, "SecretTypeMismatch",
			"the LLM provider takes another type of secret"),
		apiroute.On(secrets.ErrNotFound, http.StatusNotFound, "SecretNotFound", noSecret),
		apiroute.On(typeid.ErrID, http.StatusNotFound, "SecretNotFound", noSecret),
		apiroute.On(context.Canceled, unavailable, apiroute.Cancelled, "the request was cancelled"),
		apiroute.On(context.DeadlineExceeded, http.StatusGatewayTimeout, "Timeout",
			"this took too long"),
		apiroute.On(secrets.ErrSecretStoreUnavailable, unavailable, "SecretStoreUnavailable",
			"the store failed, see the server's log"),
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
	problem := apiroute.Find(known(), err)

	failed, ofProfile := errors.AsType[*profileError](err)
	if ofProfile && failed.field != "" && problem != nil {
		problem.Fields = []problemdetails.Field{{Name: failed.field, Detail: problem.Message}}
	}

	apiroute.Respond(h.problems, writer, request, problem, err)
}
