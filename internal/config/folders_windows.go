// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import "io"

// Windows currently uses only the explicit assets override.
func (*Folders) platform(lookupEnv, io.Writer) {}
