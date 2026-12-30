// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package tasklog keeps the newest output of one command in two files, so that
// it can be read while the command runs and again later.
//
// Every byte of output has a position, counted from 0 across stdout and stderr.
// The log holds at least the last 8 MiB of output, or all of it if there's less,
// and at most 16 MiB. While a reader is attached, a write waits for it before
// output that it hasn't read is dropped. With none attached, the oldest output
// goes.
//
// Each file is a run of records, one for each write: 4 bytes, with the stream in
// the first and the length in the other three, and then the output.
package tasklog
