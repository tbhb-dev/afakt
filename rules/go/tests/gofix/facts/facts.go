// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package facts calls functions that only the facts of their packages, one of
// the module and one of the standard library, mark for inlining.
package facts

import (
	"io/ioutil"

	"example.com/facts/dep"
)

// Read reads name.
func Read(name string) ([]byte, int, error) {
	data, err := ioutil.ReadFile(name)
	return data, dep.Old(), err
}
