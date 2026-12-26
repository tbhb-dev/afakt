// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"unicode/utf8"
)

// CheckCommand refuses a command that wouldn't reach the guest as written. The
// error never repeats it.
func CheckCommand(command []string) error {
	// A guest request is one frame of 64 KiB, and escaping can grow the text.
	const limit = 32 << 10

	data, err := json.Marshal(command)
	if err != nil {
		return errors.Join(err)
	}

	if len(data) > limit || slices.ContainsFunc(command, func(arg string) bool {
		return !utf8.ValidString(arg)
	}) {
		return fmt.Errorf("the command must be UTF-8 and at most 32 KiB: %w", os.ErrInvalid)
	}

	return nil
}
