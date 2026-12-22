// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

// Folders lists configuration files and directories for the current platform.
// Empty fields have no applicable default.
type Folders struct {
	SystemConfig, UserConfig            string
	Assets, State, Logs, Cache, Runtime string
	ServiceState, ServiceLogs           string
}

func (c *Config) host(lookup func(string) (string, bool)) error {
	paths, err := c.Folders(lookup)
	if err != nil {
		return err
	}

	return c.readHost(paths)
}

func (c *Config) readHost(paths Folders) error {
	for _, path := range []string{paths.SystemConfig, paths.UserConfig} {
		if path != "" {
			if err := c.read(path, "host", false); err != nil {
				return err
			}
		}
	}

	return nil
}
