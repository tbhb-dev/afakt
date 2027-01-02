// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults

import (
	"errors"

	"go.tbhb.dev/afakt/internal/platform/errs"
)

// FailureMode is the definition of a known fault, which has a page. The zero value names none.
type FailureMode struct{ name string }

// NewFailureMode returns the failure mode whose page has name, such as image-download-slow. Only a module's
// declarations of its failure modes call it.
func NewFailureMode(name string) FailureMode { return FailureMode{name: name} }

// String returns the name of the failure mode's page, such as image-download-slow.
func (f FailureMode) String() string { return f.name }

// ServerFolderDeleted is the loss of a file that a running server holds.
func ServerFolderDeleted() FailureMode { return NewFailureMode("server-folder-deleted") }

type faultError struct {
	fault   FailureMode
	subject string
	coded   *errs.CodeError
	err     error
}

func (e *faultError) Error() string   { return e.coded.Code + ": " + e.coded.Message }
func (e *faultError) Unwrap() []error { return []error{e.coded, e.err} }

// Wrap says that err is of the failure mode fault, and that subject has it, such as a registry's host. A command that
// fails with the result prints the failure mode's name as the code. The result is nil if err is nil, and err itself if
// fault is zero.
//
// If err already names a failure mode, that one counts, and the result is err itself. It was named closest to the
// failure, so it says the most about the cause, and a person sees one name.
//
// People and logs get the text of subject and err as it is. It must never have a secret, or text from outside afakt.
func Wrap(fault FailureMode, subject string, err error) error {
	if _, named := Of(err); named || err == nil || fault.name == "" {
		return err
	}

	coded := &errs.CodeError{Code: fault.name, Message: err.Error()}
	if subject != "" {
		coded.Message = subject + ": " + coded.Message
	}

	return &faultError{fault: fault, subject: subject, coded: coded, err: err}
}

// Of returns the failure mode that err names. If errors.Join put more than one into err, it's the first.
func Of(err error) (FailureMode, bool) {
	fault, _, cause := Named(err)

	return fault, cause != nil
}

// Named returns the failure mode, subject, and cause of the named error in err. If errors.Join put more than one into
// err, it's the first. If err names none, cause is nil.
func Named(err error) (FailureMode, string, error) {
	named, ok := errors.AsType[*faultError](err)
	if !ok {
		return FailureMode{name: ""}, "", nil
	}

	return named.fault, named.subject, named.err
}
