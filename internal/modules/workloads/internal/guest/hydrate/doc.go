// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package hydrate puts the files into a workspace before the workload's first
// container: none, or a clone of a repository that the guest's own Git makes.
// It does that once for a disk, and marks it outside the workspace when the
// files are complete.
package hydrate
