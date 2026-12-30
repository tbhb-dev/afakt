// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package audit is the module of the audit log. A module registers its actions with a
// Registry and gets a Logger for them. The module's store is its Writer and Reader. No
// program builds it yet, and the program that builds the Registry chooses the Writer.
package audit
