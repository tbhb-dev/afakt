// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import "errors"

// ErrDatabaseUnavailable means that the database couldn't answer when somebody read a
// secret's record or an LLM profile.
var ErrDatabaseUnavailable = errors.New("database unavailable")
