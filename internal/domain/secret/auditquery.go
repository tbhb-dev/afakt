// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret

import "time"

// AuditRecord is an entry as the audit log keeps it, with the time of writing.
type AuditRecord struct {
	AuditEntry

	At time.Time
}

// AuditQuery selects entries of the audit log. A zero field doesn't restrict.
type AuditQuery struct {
	SecretID    string
	From, Until time.Time // From is included, Until isn't.
}
