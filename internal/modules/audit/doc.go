// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package audit is the module of the audit log. A module registers its actions with a
// Registry and gets a Logger for them. The module's store is its Writer and Reader. The
// server gets both from the module's afaktserver package.
package audit
