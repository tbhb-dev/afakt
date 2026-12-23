// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package secretstore

/*
#cgo LDFLAGS: -framework CoreFoundation -framework Security
// The file-based keychain's functions are deprecated, and nothing replaces them.
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
#include <stdlib.h>
#include <Security/Security.h>

// forbidPrompts makes every keychain call of this process fail instead of
// opening a window.
static OSStatus forbidPrompts(void) {
	return SecKeychainSetUserInteractionAllowed(false);
}

static CFStringRef text(const char *s) {
	return CFStringCreateWithCString(NULL, s, kCFStringEncodingUTF8);
}

// query selects afakt's items in one keychain, or one of them by its key.
static CFMutableDictionaryRef query(SecKeychainRef keychain, const char *key) {
	CFMutableDictionaryRef q = CFDictionaryCreateMutable(NULL, 0,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFArrayRef in = CFArrayCreate(NULL, (const void **)&keychain, 1, &kCFTypeArrayCallBacks);
	CFDictionarySetValue(q, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(q, kSecAttrService, CFSTR("afakt"));
	CFDictionarySetValue(q, kSecMatchSearchList, in);
	CFRelease(in);
	if (key != NULL) {
		CFStringRef account = text(key);
		CFDictionarySetValue(q, kSecAttrAccount, account);
		CFRelease(account);
	}
	return q;
}

// add writes an item that only this program may read, which is the default.
static OSStatus add(SecKeychainRef keychain, const char *key, const void *value, CFIndex length) {
	CFMutableDictionaryRef q = query(keychain, key);
	CFDataRef data = CFDataCreate(NULL, value, length);
	CFStringRef label = text(key);
	CFDictionaryRemoveValue(q, kSecMatchSearchList);
	CFDictionarySetValue(q, kSecUseKeychain, keychain);
	CFDictionarySetValue(q, kSecAttrLabel, label);
	CFDictionarySetValue(q, kSecValueData, data);
	OSStatus status = SecItemAdd(q, NULL);
	CFRelease(label);
	CFRelease(data);
	CFRelease(q);
	return status;
}

static OSStatus get(SecKeychainRef keychain, const char *key, CFDataRef *data) {
	CFMutableDictionaryRef q = query(keychain, key);
	CFDictionarySetValue(q, kSecReturnData, kCFBooleanTrue);
	OSStatus status = SecItemCopyMatching(q, (CFTypeRef *)data);
	CFRelease(q);
	return status;
}

static OSStatus del(SecKeychainRef keychain, const char *key) {
	CFMutableDictionaryRef q = query(keychain, key);
	OSStatus status = SecItemDelete(q);
	CFRelease(q);
	return status;
}

// list returns the attributes of all items, without their values.
static OSStatus list(SecKeychainRef keychain, CFArrayRef *items) {
	CFMutableDictionaryRef q = query(keychain, NULL);
	CFDictionarySetValue(q, kSecReturnAttributes, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecMatchLimit, kSecMatchLimitAll);
	OSStatus status = SecItemCopyMatching(q, (CFTypeRef *)items);
	CFRelease(q);
	return status;
}

// account copies the key of one listed item. The caller frees it.
static char *account(CFArrayRef items, CFIndex i) {
	CFStringRef s = CFDictionaryGetValue(CFArrayGetValueAtIndex(items, i), kSecAttrAccount);
	CFIndex size = CFStringGetMaximumSizeForEncoding(CFStringGetLength(s), kCFStringEncodingUTF8) + 1;
	char *out = malloc(size);
	if (!CFStringGetCString(s, out, size, kCFStringEncodingUTF8)) {
		out[0] = 0;
	}
	return out;
}
*/
import "C"

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"

	"go.tbhb.dev/afakt/internal/domain/port"
)

// promptLimit bounds a call that waits for a person to answer a window.
const promptLimit = 30 * time.Second

type keychainRef = C.SecKeychainRef

// Keychain keeps items in one file-based macOS keychain. The data protection
// keychain needs a provisioning profile, and nothing here syncs to iCloud.
type Keychain struct {
	path  string
	limit time.Duration
}

// New returns a store in the user's login keychain.
func New() port.SecretValueStore { //nolint:ireturn // The type differs between systems.
	// Without a home folder the path doesn't exist, so calls report unavailable.
	home, _ := os.UserHomeDir()

	return NewKeychain(filepath.Join(home, "Library", "Keychains", "login.keychain-db"))
}

// NewKeychain returns a store in the keychain file at path.
func NewKeychain(path string) *Keychain { return &Keychain{path: path, limit: promptLimit} }

// forbidPrompts keeps the tests from ever opening a window.
func forbidPrompts() error { return status(int32(C.forbidPrompts())) }

// Put writes a new item. The item repeats its key in front of the value, so
// that Get notices contents that belong to another key.
func (k *Keychain) Put(ctx context.Context, key string, value []byte) error {
	return k.add(ctx, key, slices.Concat([]byte(key), []byte{0}, value))
}

// add writes data as the whole item.
func (k *Keychain) add(ctx context.Context, key string, data []byte) error {
	_, err := call(ctx, k, func(keychain C.SecKeychainRef) (struct{}, error) {
		name := C.CString(key)
		defer C.free(unsafe.Pointer(name))

		item := C.CBytes(data)
		defer C.free(item)

		return struct{}{}, status(int32(C.add(keychain, name, item, C.CFIndex(len(data)))))
	})

	return err
}

// Get returns the value.
func (k *Keychain) Get(ctx context.Context, key string) ([]byte, error) {
	data, err := call(ctx, k, func(keychain C.SecKeychainRef) ([]byte, error) {
		name := C.CString(key)
		defer C.free(unsafe.Pointer(name))

		var found C.CFDataRef

		err := status(int32(C.get(keychain, name, &found)))
		if err != nil {
			return nil, err
		}
		defer C.CFRelease(C.CFTypeRef(found))

		return C.GoBytes(unsafe.Pointer(C.CFDataGetBytePtr(found)), C.int(C.CFDataGetLength(found))), nil
	})
	if err != nil {
		return nil, err
	}

	value, ok := bytes.CutPrefix(data, append([]byte(key), 0))
	if !ok {
		return nil, fmt.Errorf("%w: the item of %s belongs to another key", port.ErrSecretStoreDenied, key)
	}

	return value, nil
}

// Delete deletes the item. Deleting a missing item succeeds.
func (k *Keychain) Delete(ctx context.Context, key string) error {
	_, err := call(ctx, k, func(keychain C.SecKeychainRef) (struct{}, error) {
		name := C.CString(key)
		defer C.free(unsafe.Pointer(name))

		return struct{}{}, status(int32(C.del(keychain, name)))
	})
	if errors.Is(err, port.ErrSecretNotFound) {
		return nil
	}

	return err
}

// List returns the keys that start with prefix, in order.
func (k *Keychain) List(ctx context.Context, prefix string) ([]string, error) {
	keys, err := call(ctx, k, func(keychain C.SecKeychainRef) ([]string, error) {
		var (
			items C.CFArrayRef
			keys  []string
		)

		err := status(int32(C.list(keychain, &items)))
		if err != nil {
			return nil, err
		}
		defer C.CFRelease(C.CFTypeRef(items))

		for i := range C.CFArrayGetCount(items) {
			name := C.account(items, i)
			if key := C.GoString(name); strings.HasPrefix(key, prefix) {
				keys = append(keys, key)
			}

			C.free(unsafe.Pointer(name))
		}

		slices.Sort(keys)

		return keys, nil
	})
	if errors.Is(err, port.ErrSecretNotFound) {
		return nil, nil
	}

	return keys, err
}

// Status reports the keychain's capabilities and whether it's open.
func (k *Keychain) Status(ctx context.Context) (port.SecretValueStoreCapabilities, error) {
	_, err := call(ctx, k, func(C.SecKeychainRef) (struct{}, error) { return struct{}{}, nil })

	return port.SecretValueStoreCapabilities{GuardsPrograms: true, MayPrompt: true, MaxBytes: 0}, err
}

// call runs use on the open keychain. A locked keychain fails here, because
// macOS would otherwise show a window and wait. Security.framework can't be
// cancelled, so a call that outlasts its limit finishes on its own, and a late
// Put still writes its item. A call that nobody answers within the store's limit
// reports locked, because a person has to act first.
func call[T any](parent context.Context, k *Keychain, use func(keychainRef) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(parent, k.limit)
	defer cancel()

	type result struct {
		value T
		err   error
	}

	done := make(chan result, 1)

	if ctx.Err() == nil {
		go func() {
			var r result

			keychain, err := unlocked(k.path)
			if err == nil {
				r.value, err = use(keychain)

				C.CFRelease(C.CFTypeRef(keychain))
			}

			r.err = err
			done <- r
		}()
	}

	select {
	case r := <-done:
		return r.value, r.err
	case <-ctx.Done():
		var none T

		if parent.Err() == nil {
			return none, fmt.Errorf("%w: nobody answered", port.ErrSecretStoreLocked)
		}

		return none, errors.Join(port.ErrSecretStoreUnavailable, parent.Err())
	}
}

// unlocked opens the keychain at path. The caller releases it.
func unlocked(path string) (C.SecKeychainRef, error) {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))

	var (
		keychain, none C.SecKeychainRef
		state          C.SecKeychainStatus
	)

	err := status(int32(C.SecKeychainOpen(name, &keychain)))
	if err != nil {
		return none, err
	}

	// Opening succeeds for a missing file, and this call doesn't.
	err = status(int32(C.SecKeychainGetStatus(keychain, &state)))
	if err == nil && state&C.kSecUnlockStateStatus == 0 {
		err = port.ErrSecretStoreLocked
	}

	if err != nil {
		C.CFRelease(C.CFTypeRef(keychain))

		return none, err
	}

	return keychain, nil
}

// status names the failure that an OSStatus of Security.framework stands for.
func status(code int32) error {
	var kind error

	switch C.OSStatus(code) {
	case C.errSecSuccess:
		return nil
	case C.errSecItemNotFound:
		kind = port.ErrSecretNotFound
	case C.errSecDuplicateItem:
		kind = port.ErrSecretExists
	case C.errSecAuthFailed, C.errSecUserCanceled, C.errSecInteractionNotAllowed, C.errSecInvalidOwnerEdit:
		// The keychain is open here, so this is a refusal for one item.
		kind = port.ErrSecretStoreDenied
	default:
		kind = port.ErrSecretStoreUnavailable
	}

	return fmt.Errorf("%w: keychain status %d", kind, code)
}
