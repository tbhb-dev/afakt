// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import "errors"

// ErrSchema reports invalid or incomplete schema inputs.
var ErrSchema = errors.New("invalid schema")
