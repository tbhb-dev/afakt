// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"context"
	"errors"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/apiroute"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const (
	unprocessable = http.StatusUnprocessableEntity
	unavailable   = http.StatusServiceUnavailable
	tooLarge      = http.StatusRequestEntityTooLarge

	storeDown = "SecretStoreUnavailable"
	noSecret  = "no such secret"
	// keyFile is what gives afakt-server-next its key file.
	keyFile = "AFAKT_NEXT_SECRETS_KEY_FILE (--secrets-key-file)"
)

// ofRecords is how the API answers what's wrong with a secret or a request for one.
func ofRecords() []apiroute.Known {
	return []apiroute.Known{
		apiroute.On(secrets.ErrNotFound, http.StatusNotFound, "SecretNotFound", noSecret),
		apiroute.On(typeid.ErrID, http.StatusNotFound, "SecretNotFound", noSecret),
		apiroute.On(secrets.ErrNameTaken, http.StatusConflict, "SecretExists",
			"another secret has this name"),
		apiroute.On(secrets.ErrSignInTooLarge, tooLarge, "SecretTooLarge",
			"this computer's store of secrets can't hold a sign-in of this type. Set "+
				keyFile+" to a key file, and restart the server"),
		apiroute.On(secrets.ErrSecretTooLarge, tooLarge, "SecretTooLarge",
			"the data is over the size limit"),
		apiroute.On(secrets.ErrInvalidName, unprocessable, "InvalidName",
			"a name has 1 to 63 of a-z, 0-9, and hyphens, and starts with a letter"),
		apiroute.On(secrets.ErrUnknownType, unprocessable, "UnknownType",
			"afakt has no such secret type"),
		apiroute.On(secrets.ErrTypeUnavailable, unprocessable, "TypeUnavailable",
			"no provider has this type"),
	}
}

// ofStore is how the API answers what the audit log, the store, and an ended context do.
// An ended context comes before the store that it stopped. Only a create and its dry run
// reach the store, so its errors can name the create.
func ofStore() []apiroute.Known {
	return []apiroute.Known{
		apiroute.On(secrets.ErrAuditUnavailable, unavailable, "AuditUnavailable",
			"the audit log failed"),
		apiroute.On(secrets.ErrSecretStoreLocked, unavailable, "SecretStoreLocked",
			"the keychain is locked, so the server didn't create the secret. Log in at the "+
				"Mac, or run security unlock-keychain, and try again"),
		apiroute.On(secrets.ErrSecretStoreUnanswered, unavailable, "SecretStoreUnanswered",
			"the keychain didn't answer in time, so the server didn't create the secret. If "+
				"the Mac shows a window about afakt, choose Always Allow there, and try again"),
		apiroute.On(secrets.ErrSecretStoreDenied, unavailable, "SecretStoreDenied",
			"the system refused access to its store of secrets, so the server didn't create "+
				"the secret. Try again. On a Mac, choose Always Allow if it asks"),
		apiroute.On(context.Canceled, unavailable, apiroute.Cancelled,
			"the request was cancelled"),
		apiroute.On(context.DeadlineExceeded, http.StatusGatewayTimeout, "Timeout",
			"this took too long"),
		apiroute.On(secrets.ErrNoSecretStore, unavailable, storeDown,
			"this server can't create secrets, because it has no store for them. Set "+
				keyFile+" to a key file, and restart the server"),
		apiroute.On(secrets.ErrPostgres, unavailable, storeDown,
			"this server can't create secrets, because it uses PostgreSQL and has no key to "+
				"encrypt them. Set "+keyFile+" to a key file, and restart the server"),
		apiroute.On(secrets.ErrSecretStoreUnavailable, unavailable, storeDown,
			"the store failed, see the server's log"),
	}
}

// ofProvider is how the API answers each code of a provider's failure. A code that isn't
// here is a failure of the server.
func ofProvider() map[secrets.Code]apiroute.Known {
	internal := apiroute.On(nil, http.StatusInternalServerError, "InternalError",
		"the server's log says what failed")
	answer := func(status int, code, detail string) apiroute.Known {
		return apiroute.On(nil, status, code, detail)
	}

	return map[secrets.Code]apiroute.Known{
		secrets.ValueInvalid: answer(unprocessable, "ValueInvalid", "this isn't a whole secret"),
		secrets.ValueRefused: answer(unprocessable, "ValueRefused", "the vendor refuses the value"),
		secrets.ToolMissing: answer(unprocessable, "ToolMissing",
			"the vendor's tool isn't installed"),
		secrets.ToolUntested: answer(unprocessable, "ToolUntested",
			"afakt doesn't accept this version of the tool"),
		secrets.ToolFailed: answer(unprocessable, "ToolFailed", "the vendor's tool failed"),
		secrets.CheckFailed: answer(http.StatusBadGateway, "CheckFailed",
			"the server couldn't check the value"),
		secrets.Timeout: answer(http.StatusGatewayTimeout, "Timeout", "this took too long"),
		secrets.Cancelled: answer(
			unavailable,
			apiroute.Cancelled,
			"the request was cancelled",
		),
		secrets.Internal:       internal,
		secrets.SignInUnusable: internal,
	}
}

// problemOf returns the problem of the module's error, or nil for a failure of the server.
// The detail of a provider's failure, in afakt's own words, takes the place of the one here.
func problemOf(err error) *problemdetails.Error {
	failure, provided := errors.AsType[*secrets.Error](err)
	if !provided {
		return apiroute.Find(append(ofRecords(), ofStore()...), err)
	}

	one, known := ofProvider()[failure.Code]
	if !known {
		return nil
	}

	if failure.Detail != "" {
		one.Detail = failure.Detail
	}

	return problemdetails.New(one.Status, one.Code, one.Detail)
}

// fail answers the error of a method.
func (h *Handler) fail(writer http.ResponseWriter, request *http.Request, err error) {
	apiroute.Respond(h.problems, writer, request, problemOf(err), err)
}
