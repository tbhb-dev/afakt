// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
)

// containerError replaces guest reasons that people shouldn't see raw.
func containerError(err error) error {
	answer, ok := errors.AsType[*guestconn.GuestError](err)
	if ok && answer.Data.Reason == "streams_unsupported" {
		return errImageTooOld
	}

	return networkError(err)
}

// networkError says in afakt's own words which part of the guest's network
// failed. The guest's text stays out, because it can have paths and output of
// commands. Any other error stays as it is.
func networkError(err error) error {
	parts := map[string]string{
		"network_names":    "the guest refused the names that programs may look up",
		"network_dns":      "the guest's name server did not start",
		"network_resolver": "the guest couldn't write its resolv.conf",
		"network_capture":  "the guest can't capture the connections of programs",
		"network_setup":    "the guest gave no known reason",
	}

	answer, ok := errors.AsType[*guestconn.GuestError](err)
	if ok && parts[answer.Data.Reason] != "" {
		return fmt.Errorf("%w: %s", errNetwork, parts[answer.Data.Reason])
	}

	return err
}
