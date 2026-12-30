// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
)

func TestPEMBlock(t *testing.T) {
	t.Parallel()

	const one = "-----BEGIN A-----\nbWFkZSB1cA==\n-----END A-----"

	for text, want := range map[string]bool{
		one: true, one + "\n": true, one + "\r\n\n": true,
		"": false, "\n" + one: false, "x\n" + one: false, one + "x": false, one + " ": false,
		one + "\n-----": false, one + "\n" + one: false,
		"-----BEGIN A-----\nbWFkZSB1cA==": false, "-----BEGIN A-----\n" + one: false,
		"-----BEGIN A-----\n?\n-----END B-----": false,
	} {
		block, ok := domain.PEMBlock(text)
		read := block != nil && block.Type == "A" && string(block.Bytes) == "made up"

		if ok != want || read != want {
			t.Errorf("%q: %t", text, ok)
		}
	}
}
