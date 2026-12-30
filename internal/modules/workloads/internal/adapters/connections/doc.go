// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package connections gives each connection that a program of a workload makes its way in the workload proxy. One to
// the model proxy or to a host with a credential goes to the [Endpoint], which ends its encryption. Every other one
// goes to the site, with its bytes unread.
package connections
