// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package filestest checks and changes who may use a file, and checks whether it's
// sparse, the way of the system that a test runs on. Each system has HasMode,
// LetOthersRead and HasSparseness in a file of its own.
package filestest
