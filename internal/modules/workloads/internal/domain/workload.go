// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

// KilledStatus is the exit status of a process that a kill ended: 128 and the number
// of SIGKILL, which is 9 on every system that runs a guest.
const KilledStatus = 128 + 9
