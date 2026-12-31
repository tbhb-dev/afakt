// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package windows

import (
	"errors"
	"fmt"
	"syscall"

	"github.com/danieljoos/wincred"
	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/secret"
)

// headName names the attribute that holds the start of a long item.
const headName = "afakt_head"

// errortype can't tell how this type is used otherwise.
var _ error = syscall.Errno(0)

// read returns the generic credential of the target name.
func read(target string) (item, error) {
	var got item

	found, err := wincred.GetGenericCredential(target)
	if err != nil {
		return got, failure(err)
	}

	got.target, got.user, got.blob = target, found.UserName, found.CredentialBlob

	for _, attribute := range found.Attributes {
		if attribute.Keyword == headName {
			got.head = attribute.Value
		}
	}

	return got, nil
}

// write writes a generic credential, over one that has the same target name. It
// stays across logons, on this computer only.
func write(from item) error {
	made := wincred.NewGenericCredential(from.target)
	made.UserName, made.CredentialBlob = from.user, from.blob
	made.Persist = wincred.PersistLocalMachine

	if len(from.head) > 0 {
		var head wincred.CredentialAttribute

		head.Keyword, head.Value = headName, from.head
		made.Attributes = []wincred.CredentialAttribute{head}
	}

	err := made.Write()
	if err != nil {
		return failure(err)
	}

	return nil
}

// remove deletes the generic credential of the target name.
func remove(target string) error {
	var doomed wincred.GenericCredential

	doomed.TargetName = target

	err := doomed.Delete()
	if err != nil {
		return failure(err)
	}

	return nil
}

// enumerate returns the target and user names of the credentials that the filter
// matches: the start of a target name, and then an asterisk. No match is no error.
func enumerate(filter string) ([]item, error) {
	found, err := wincred.FilteredList(filter)
	if err != nil {
		return nil, failure(err)
	}

	items := make([]item, 0, len(found))

	for _, one := range found {
		var listed item

		listed.target, listed.user = one.TargetName, one.UserName
		items = append(items, listed)
	}

	return items, nil
}

// failure names the failure that a Win32 error code of these calls stands for.
func failure(code error) error {
	kind := secret.ErrUnavailable

	switch {
	case errors.Is(code, windows.ERROR_NOT_FOUND):
		kind = secret.ErrNotFound
	case errors.Is(code, windows.ERROR_NO_SUCH_LOGON_SESSION):
		// A logon over a network has no credential set, so it has no store at all.
		kind = secret.ErrNoStore
	case errors.Is(code, windows.ERROR_ACCESS_DENIED):
		kind = secret.ErrDenied
	}

	return fmt.Errorf("%w: Credential Manager: %w", kind, code)
}
