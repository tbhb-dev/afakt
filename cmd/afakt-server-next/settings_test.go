// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"errors"
	"strings"
	"testing"
)

const (
	afOrigin     = "https://af-api.example.test:8444"
	afOriginFlag = "--af-api-origin=" + afOrigin
)

// The address of the af API comes from the file, the variable and the flag, each over
// the one before.
func TestAFAPIOriginSetting(t *testing.T) {
	t.Parallel()

	const fromEnv = "https://env.example.test"

	file := writeConfig(t, "[server]\naf_api_origin = 'https://file.example.test'")

	for want, test := range map[string]struct {
		args []string
		env  map[string]string
	}{
		"https://file.example.test": {nil, map[string]string{configEnv: file}},
		fromEnv:                     {nil, map[string]string{configEnv: file, afAPIOriginEnv: fromEnv}},
		afOrigin:                    {[]string{afOriginFlag}, map[string]string{afAPIOriginEnv: fromEnv}},
	} {
		cfg, err := loadWithEnv(append([]string{testDataDirFlag()}, test.args...), test.env)
		if err != nil || cfg.server.AFAPIOrigin != want {
			t.Errorf("want %s: got %q, %v", want, cfg.server.AFAPIOrigin, err)
		}
	}

	_, err := loadWithEnv([]string{testDataDirFlag()},
		map[string]string{afAPIOriginEnv: "http://example.test"})
	if !errors.Is(err, errAPIOrigin) || !strings.Contains(err.Error(), "server.af_api_origin") {
		t.Error("an origin without TLS:", err)
	}
}
