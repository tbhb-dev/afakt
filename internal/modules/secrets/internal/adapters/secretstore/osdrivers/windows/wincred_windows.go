// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//nolint:gosec // Credential Manager's functions take pointers.
package windows

import (
	"errors"
	"fmt"
	"slices"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/secret"
)

// Credential Manager's functions, in advapi32.dll. golang.org/x/sys/windows
// doesn't declare them.
//
//nolint:gochecknoglobals // Handles to the library's functions.
var (
	library         = windows.NewLazySystemDLL("advapi32.dll")
	writeCredential = library.NewProc("CredWriteW")
	readCredential  = library.NewProc("CredReadW")
	dropCredential  = library.NewProc("CredDeleteW")
	listCredentials = library.NewProc("CredEnumerateW")
	freeCredentials = library.NewProc("CredFree")
)

const (
	// headName names the attribute that holds the start of a long item.
	headName = "afakt_head"
	// generic is the type of a program's own credential (CRED_TYPE_GENERIC).
	generic = 1
	// localMachine keeps a credential across logons, on this computer only
	// (CRED_PERSIST_LOCAL_MACHINE).
	localMachine = 2
)

// credential is CREDENTIALW.
type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         *attribute
	TargetAlias        *uint16
	UserName           *uint16
}

// attribute is CREDENTIAL_ATTRIBUTEW.
type attribute struct {
	Keyword   *uint16
	Flags     uint32
	ValueSize uint32
	Value     *byte
}

// errortype can't tell how this type is used otherwise.
var _ error = syscall.Errno(0)

// read returns the generic credential of the target name.
func read(target string) (item, error) {
	var got item

	name, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return got, failure(err)
	}

	var found *credential

	done, _, err := readCredential.Call(
		uintptr(unsafe.Pointer(name)), generic, 0, uintptr(unsafe.Pointer(&found)),
	)
	// Windows sets found when the call succeeds, which nilaway can't see.
	if done == 0 || found == nil {
		return got, failure(err)
	}

	defer free(unsafe.Pointer(found))

	// What Windows returns is its own memory until the free, so copy it.
	got.target, got.user = target, windows.UTF16PtrToString(found.UserName)
	got.blob = slices.Clone(unsafe.Slice(found.CredentialBlob, found.CredentialBlobSize))

	for _, one := range unsafe.Slice(found.Attributes, found.AttributeCount) {
		if windows.UTF16PtrToString(one.Keyword) == headName {
			got.head = slices.Clone(unsafe.Slice(one.Value, one.ValueSize))
		}
	}

	return got, nil
}

// write writes a generic credential, over one that has the same target name. It
// stays across logons, on this computer only.
func write(from item) error {
	target, targetErr := windows.UTF16PtrFromString(from.target)
	user, userErr := windows.UTF16PtrFromString(from.user)
	keyword, keywordErr := windows.UTF16PtrFromString(headName)

	err := errors.Join(targetErr, userErr, keywordErr)
	if err != nil {
		return failure(err)
	}

	var made credential

	made.Type, made.Persist = generic, localMachine
	made.TargetName, made.UserName = target, user
	made.CredentialBlob = unsafe.SliceData(from.blob)
	made.CredentialBlobSize = uint32(len(from.blob))

	if len(from.head) > 0 {
		var head attribute

		head.Keyword = keyword
		head.Value, head.ValueSize = unsafe.SliceData(from.head), uint32(len(from.head))
		made.Attributes, made.AttributeCount = &head, 1
	}

	done, _, err := writeCredential.Call(uintptr(unsafe.Pointer(&made)), 0)
	if done == 0 {
		return failure(err)
	}

	return nil
}

// remove deletes the generic credential of the target name.
func remove(target string) error {
	name, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return failure(err)
	}

	done, _, err := dropCredential.Call(uintptr(unsafe.Pointer(name)), generic, 0)
	if done == 0 {
		return failure(err)
	}

	return nil
}

// enumerate returns the target and user names of the credentials that the filter
// matches: the start of a target name, and then an asterisk. No match is no error.
func enumerate(filter string) ([]item, error) {
	pattern, err := windows.UTF16PtrFromString(filter)
	if err != nil {
		return nil, failure(err)
	}

	var (
		count uint32
		found **credential
	)

	done, _, err := listCredentials.Call(
		uintptr(unsafe.Pointer(pattern)), 0,
		uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&found)),
	)
	if done == 0 {
		if errors.Is(err, windows.ERROR_NOT_FOUND) {
			return nil, nil
		}

		return nil, failure(err)
	}

	defer free(unsafe.Pointer(found))

	items := make([]item, 0, count)

	for _, one := range unsafe.Slice(found, count) {
		var listed item

		listed.target = windows.UTF16PtrToString(one.TargetName)
		listed.user = windows.UTF16PtrToString(one.UserName)
		items = append(items, listed)
	}

	return items, nil
}

// free gives back the memory that a read or a list returned.
func free(buffer unsafe.Pointer) {
	freeCredentials.Call(uintptr(buffer)) //nolint:errcheck // CredFree returns nothing.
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
