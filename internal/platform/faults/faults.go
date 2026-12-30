// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package faults has the type of a known fault, and makes calls that can meet one. Each module declares its own faults.
package faults

import (
	"errors"

	"go.tbhb.dev/afakt/internal/platform/errs"
)

// Fault is a known fault, which has a page. The zero value names none.
type Fault struct{ name string }

// Declare returns the fault whose page has name, such as image-download-slow. Only a module's declarations of its
// faults call it.
func Declare(name string) Fault { return Fault{name: name} }

// String returns the name of the fault's page, such as image-download-slow.
func (f Fault) String() string { return f.name }

type faultError struct {
	fault   Fault
	subject string
	coded   *errs.CodeError
	err     error
}

func (e *faultError) Error() string   { return e.coded.Code + ": " + e.coded.Message }
func (e *faultError) Unwrap() []error { return []error{e.coded, e.err} }

// Wrap says that err is fault, and that subject has it, such as a registry's host. A command that fails with the
// result prints the fault's name as the code. The result is nil if err is nil, and err itself if fault is zero.
//
// If err already names a fault, that one counts, and the result is err itself. It was named closest to the failure, so
// it says the most about the cause, and a person sees one name.
//
// People and logs get the text of subject and err as it is. It must never have a secret, or text from outside afakt.
func Wrap(fault Fault, subject string, err error) error {
	if _, named := Of(err); named || err == nil || fault.name == "" {
		return err
	}

	coded := &errs.CodeError{Code: fault.name, Message: err.Error()}
	if subject != "" {
		coded.Message = subject + ": " + coded.Message
	}

	return &faultError{fault: fault, subject: subject, coded: coded, err: err}
}

// Of returns the fault that err names. If errors.Join put more than one into err, it's the first.
func Of(err error) (Fault, bool) {
	var fault Fault

	named, ok := errors.AsType[*faultError](err)
	if ok {
		fault = named.fault
	}

	return fault, ok
}
