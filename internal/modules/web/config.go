// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package web

const defaultPort = 8082 // Beside 8080 and 8081.

// Config is what the web UI's listener reads at start.
type Config struct {
	Origin    string   `toml:"origin"` // Without it, there's no web UI.
	Addresses []string `toml:"addresses"`
	Port      uint16   `toml:"port"`
}

// DefaultConfig returns a configuration without a web UI. Once it has an origin, the
// listener is on the computer's own addresses, and browsers try both.
func DefaultConfig() Config {
	return Config{Origin: "", Addresses: []string{"127.0.0.1", "::1"}, Port: defaultPort}
}
