// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package lookups looks up the names of a workload's programs in the workload proxy. It asks the host's name
// servers, checks every address of an answer with the check of a connection, and gives the guest a virtual address
// in place of the real ones, which it keeps and connects to. Both the guest's query and a name server's answer are
// hostile input.
package lookups
