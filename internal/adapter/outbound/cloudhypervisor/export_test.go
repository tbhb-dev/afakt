// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package cloudhypervisor

import "context"

// FakeHost replaces what the driver checks on the host, apart from its programs.
func (d *Driver) FakeHost(kvm string, sandbox func(context.Context) error) {
	d.host = host{kvm: kvm, sandbox: sandbox}
}
