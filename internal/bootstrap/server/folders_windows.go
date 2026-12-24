// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import "errors"

// trustedPath refuses every path, because Windows has no secret store yet.
func trustedPath(string) (string, error) { return "", errors.ErrUnsupported }
