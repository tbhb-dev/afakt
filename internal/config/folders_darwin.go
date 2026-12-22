// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import "io"

func (f *Folders) platform(lookup lookupEnv, _ io.Writer) {
	if f.Assets == "" {
		f.Assets = lookup.xdg("XDG_STATE_HOME", ".local/state", "afakt/workloads")
	}
}
