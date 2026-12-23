// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config_test

import "testing"

func hostFiles(_ *testing.T, _ func(string, string), env map[string]string) []string {
	env["AFAKT_NO_USER_CONFIG"] = enabled

	return nil
}
