// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package machineid

const systemName = "linux"

func read() (string, error) {
	return readFiles([]string{"/etc/machine-id", "/var/lib/dbus/machine-id"})
}
