// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package patch makes the patch from a commit to the files of a workspace in the
// guest. It runs Git as root with a Git folder of its own, so that nothing of
// the agent's runs.
package patch
