// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

func (f *Folders) platform(lookup func(string) (string, bool)) {
	if f.Assets == "" {
		f.Assets = xdg(lookup, "XDG_STATE_HOME", ".local/state", "workloads")
	}
}
