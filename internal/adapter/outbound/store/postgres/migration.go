// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres

import _ "embed"

//go:embed migrations/001_events.sql
var createEvents string

//go:embed migrations/002_agent.sql
var createAgent string
