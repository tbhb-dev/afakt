// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package controlwire

import (
	"errors"
	"slices"
	"strings"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/platform/strictjson"
)

var (
	errTarget = errors.New("signal names one of container and task_id")
	errNUL    = errors.New("a NUL in an argument, a variable or a path")
	errTunnel = errors.New("tunnel has one id for both streams")
	errCode   = errors.New("code is absent for lost, and required otherwise")
	errStatus = errors.New("truncated has only missed_bytes")
	errNoMiss = errors.New("exit has no missed_bytes")
)

// CheckSignal checks that params names one thing to signal. It returns
// [strictjson.ErrInvalid] otherwise, as all the rules of this package do.
func CheckSignal(params guestv1.SignalParams) error {
	if (params.Container == nil) == (params.TaskId == nil) {
		return strictjson.Invalid(errTarget)
	}

	return nil
}

// CheckExec checks the command and its streams.
func CheckExec(params guestv1.ExecParams) error {
	err := tunnel(params.Tunnel)
	if err != nil {
		return err
	}

	return noNUL(
		params.Command.Args,
		value(params.Command.Env),
		[]string{value(params.Command.Dir)},
	)
}

// CheckAttach checks the streams.
func CheckAttach(params guestv1.AttachParams) error {
	return tunnel(&params.Tunnel)
}

// CheckExecStatus checks that the fields are those of the status's type.
func CheckExecStatus(status guestv1.ExecStatus) error {
	if status.Type == guestv1.ExecStatusTypeTruncated {
		if status.MissedBytes == nil || status.Code != nil || status.Lost != nil {
			return strictjson.Invalid(errStatus)
		}

		return nil
	}

	if status.MissedBytes != nil {
		return strictjson.Invalid(errNoMiss)
	}

	if value(status.Lost) != (status.Code == nil) {
		return strictjson.Invalid(errCode)
	}

	return nil
}

func tunnel(streams *guestv1.ExecTunnel) error {
	if streams != nil && streams.Id == streams.InputId {
		return strictjson.Invalid(errTunnel)
	}

	return nil
}

func noNUL(lists ...[]string) error {
	nul := func(text string) bool { return strings.ContainsRune(text, 0) }
	if slices.ContainsFunc(slices.Concat(lists...), nul) {
		return strictjson.Invalid(errNUL)
	}

	return nil
}

//nolint:ireturn // The field's own type.
func value[T any](field *T) T {
	if field == nil {
		var zero T

		return zero
	}

	return *field
}
