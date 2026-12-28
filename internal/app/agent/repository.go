// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import "errors"

// ErrNoRepository is for a launch that has no repository, or none anymore.
var ErrNoRepository = errors.New("the launch has no repository")
