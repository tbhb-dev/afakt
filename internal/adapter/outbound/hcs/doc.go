// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package hcs runs VMs with Windows' Host Compute Service, the part of Hyper-V
// that containers use. It runs only on Windows: on other systems it has no
// driver, only the parts that make no Windows call, so that their tests run
// there too.
package hcs
