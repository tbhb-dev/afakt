// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"errors"
	"slices"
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

func TestAFAPIListenerSettings(t *testing.T) {
	t.Parallel()

	const fileAddress = "198.51.100.7"

	file := writeConfig(t, "[server]\naf_api_addresses = ['"+fileAddress+"']\naf_api_port = 1234")
	fileEnv := map[string]string{configEnv: file}
	env := map[string]string{
		configEnv: file, afAPIAddressesEnv: "192.0.2.2,192.0.2.3", afAPIPortEnv: "4321",
	}

	for _, test := range []struct {
		flags []string
		env   map[string]string
		want  []string
		port  uint16
	}{
		{nil, nil, []string{loopbackV4, loopbackV6}, 9442},
		{nil, fileEnv, []string{fileAddress}, 1234},
		{nil, env, []string{"192.0.2.2", "192.0.2.3"}, 4321},
		{[]string{"--af-api-address=" + loopbackV6, afFreePortFlag}, env, []string{loopbackV6}, 0},
	} {
		cfg, err := loadWithEnv(append([]string{testDataDirFlag()}, test.flags...), test.env)
		if err != nil || !slices.Equal(cfg.server.AFAPIAddresses, test.want) ||
			cfg.server.AFAPIPort != test.port {
			t.Errorf("want %v port %d: got %v port %d, %v", test.want, test.port,
				cfg.server.AFAPIAddresses, cfg.server.AFAPIPort, err)
		}
	}

	for key, test := range map[string]struct {
		value string
		want  error
	}{
		afAPIAddressesEnv: {"localhost", errAPIAddress},
		afAPIPortEnv:      {"65536", errAPIPort},
	} {
		_, err := loadWithEnv([]string{testDataDirFlag()}, map[string]string{key: test.value})
		if !errors.Is(err, test.want) {
			t.Errorf("%s: %v, want %v", key, err, test.want)
		}
	}
}
