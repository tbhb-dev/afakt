// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package actions declares what the audit log records about identities.
package actions

import "go.tbhb.dev/afakt/internal/modules/audit"

// CertificateIssued is the action of giving a party its certificate for the proof of
// its lasting key. A renewal with a certificate has no record.
func CertificateIssued() audit.Action {
	return audit.Action{Name: "certificates.issue", Kind: audit.HandOver}
}

// CertificateChecked is the action of checking a certificate that a party shows. Only a
// refusal of one that the server didn't issue has a record.
func CertificateChecked() audit.Action {
	return audit.Action{Name: "certificates.check", Kind: audit.After}
}

// All returns every action of identities.
func All() []audit.Action { return []audit.Action{CertificateIssued(), CertificateChecked()} }
