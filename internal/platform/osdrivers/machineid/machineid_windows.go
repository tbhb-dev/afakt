// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package machineid

import (
	"fmt"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	systemName    = "windows"
	windowsSource = `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Cryptography\MachineGuid`
)

func read() (string, error) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`,
		registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return "", fmt.Errorf("%w: open %s: %w", ErrUnavailable, windowsSource, err)
	}

	defer func() { _ = key.Close() }()

	raw, _, err := key.GetStringValue("MachineGuid")
	if err != nil {
		return "", fmt.Errorf("%w: read %s: %w", ErrUnavailable, windowsSource, err)
	}

	return normalize(raw, windowsSource)
}

func currentUser() (string, error) {
	account, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("look up running user: %w", err)
	}

	name, _, _, err := account.User.Sid.LookupAccount("")
	if err != nil {
		return "", fmt.Errorf("look up running user name: %w", err)
	}

	if name == "" {
		return "", fmt.Errorf("%w: running user has no name", ErrUnavailable)
	}

	return name, nil
}
