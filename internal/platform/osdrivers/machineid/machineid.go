// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package machineid reads the operating system's own identifier for this computer and
// derives the deterministic identifier of af for the running user on this computer.
package machineid

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

var (
	// ErrUnavailable reports that the operating system has no usable machine ID.
	ErrUnavailable = errors.New("machine ID unavailable")
	// ErrInvalidInput reports a missing or NUL-containing input to af ID derivation.
	ErrInvalidInput = errors.New("invalid af ID input")
)

// afNamespace is the fixed, never-changing namespace UUID
// (8761a056-2211-5462-ae1d-e819cd363058) used for deriving the af identifier.
func afNamespace() uuid.UUID {
	return uuid.UUID{
		0x87, 0x61, 0xa0, 0x56, 0x22, 0x11, 0x54, 0x62,
		0xae, 0x1d, 0xe8, 0x19, 0xcd, 0x36, 0x30, 0x58,
	}
}

// ID returns the operating system's own identifier for this computer in lowercase without
// white space:
//   - Linux: /etc/machine-id, then /var/lib/dbus/machine-id.
//   - macOS: IOPlatformUUID of IOPlatformExpertDevice, read in process without a child.
//   - Windows: MachineGuid under HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Cryptography from
//     the 64-bit registry view.
//
// It fails with an error wrapping [ErrUnavailable] that names where it looked when the ID
// is missing, empty, all zeros, contains white space, or is "uninitialized" on Linux. It
// never falls back to a host name, hardware address, or random value.
func ID() (string, error) { return read() }

// AFID returns the deterministic identifier of af for the running user on this computer.
//
// It computes a version 5 UUID under the fixed namespace UUID
// 8761a056-2211-5462-ae1d-e819cd363058 over three parts separated by a zero byte ('\x00'):
//  1. The operating system name ("linux", "darwin", or "windows").
//  2. The computer's normalized machine ID from [ID].
//  3. The running user's account name from the operating system (never USER or USERNAME
//     from the environment, and without a Windows host-name domain prefix).
//
// On Windows, a local account and a domain account with the same name on one computer
// share one ID.
func AFID() (string, error) {
	machineID, err := ID()
	if err != nil {
		return "", err
	}

	username, err := currentUser()
	if err != nil {
		return "", err
	}

	return DeriveAFID(systemName, machineID, username)
}

// DeriveAFID computes the version 5 UUID of af for the given triple using the fixed
// namespace UUID 8761a056-2211-5462-ae1d-e819cd363058 over
// "<system>\x00<machineID>\x00<username>".
func DeriveAFID(system, machineID, username string) (string, error) {
	if system == "" || machineID == "" || username == "" {
		return "", fmt.Errorf("%w: system, machine ID, and username are required", ErrInvalidInput)
	}

	if strings.ContainsRune(system+machineID+username, 0) {
		return "", fmt.Errorf("%w: inputs must not contain a zero byte", ErrInvalidInput)
	}

	payload := system + "\x00" + machineID + "\x00" + username

	return uuid.NewSHA1(afNamespace(), []byte(payload)).String(), nil
}

func readFiles(paths []string) (string, error) {
	reasons := make([]string, 0, len(paths))

	for _, path := range paths {
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			// The error of [os.ReadFile] names the path too, and what it wraps doesn't.
			reasons = append(reasons, fmt.Sprintf("%s (%v)", path, errors.Unwrap(err)))

			continue
		}

		value, err := normalize(string(data), path)
		if err == nil {
			return value, nil
		}

		reasons = append(reasons, strings.TrimPrefix(err.Error(), ErrUnavailable.Error()+": "))
	}

	return "", fmt.Errorf("%w: checked %s", ErrUnavailable, strings.Join(reasons, "; "))
}

func normalize(raw, source string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))

	switch {
	case value == "":
		return "", fmt.Errorf("%w: %s is empty", ErrUnavailable, source)
	case strings.ContainsFunc(value, unicode.IsSpace):
		return "", fmt.Errorf("%w: %s contains white space", ErrUnavailable, source)
	case value == "uninitialized":
		return "", fmt.Errorf("%w: %s is uninitialized", ErrUnavailable, source)
	case strings.Trim(value, "0-") == "":
		return "", fmt.Errorf("%w: %s is all zeros", ErrUnavailable, source)
	default:
		return value, nil
	}
}
