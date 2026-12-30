// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package systems_test

import "testing"

// TestMovedDrivers plants code for one system in the new tree's folder for it.
func TestMovedDrivers(t *testing.T) {
	t.Parallel()

	const inside, outside, importer = "internal/platform/osdrivers/p/a_linux.go",
		"internal/platform/p/a_linux.go", "internal/platform/q/a.go"

	for name, mistake := range map[string]planted{
		"a file for Linux in osdrivers is fine": {map[string]string{inside: shared}, ""},
		"the same file outside it is not":       {map[string]string{outside: shared}, outside},
		"nor is an import from every system": {map[string]string{
			inside:   shared,
			importer: "package q\nimport _ \"" + module + "internal/platform/osdrivers/p\"\n",
		}, importer},
	} {
		mistake.check(t, name)
	}
}
