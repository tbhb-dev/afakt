// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package faults names the known faults of afakt. The build makes one Fault for each fault page.
package faults

import (
	"errors"

	"go.tbhb.dev/afakt/internal/support/errs"
)

// Fault is a known fault. Only the build makes one, from the fault's page.
type Fault struct{ name string }

// String returns the name of the fault's page, such as image-download-slow.
func (f Fault) String() string { return f.name }

type faultError struct {
	fault Fault
	coded *errs.CodeError
	err   error
}

func (e *faultError) Error() string   { return e.coded.Code + ": " + e.coded.Message }
func (e *faultError) Unwrap() []error { return []error{e.coded, e.err} }

// Wrap says that err is fault, and that subject has it, such as a registry's host. A command that fails with the
// result prints the fault's name as the code. The result is nil if err is nil, and err itself if fault is zero.
//
// People and logs get the text of subject and err as it is. It must never have a secret, or text from outside afakt.
func Wrap(fault Fault, subject string, err error) error {
	if err == nil || fault.name == "" {
		return err
	}

	coded := &errs.CodeError{Code: fault.name, Message: err.Error()}
	if subject != "" {
		coded.Message = subject + ": " + coded.Message
	}

	return &faultError{fault: fault, coded: coded, err: err}
}

// Of returns the fault that err names. If there's more than one, it's the outermost.
func Of(err error) (Fault, bool) {
	var fault Fault

	named, ok := errors.AsType[*faultError](err)
	if ok {
		fault = named.fault
	}

	return fault, ok
}
