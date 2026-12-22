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

func (c *Config) readHost(paths Folders, lookupErr error) error {
	if lookupErr != nil {
		return lookupErr
	}

	for _, path := range []string{paths.SystemConfig, paths.UserConfig} {
		if path == "" {
			continue
		}

		err := c.read(path, "host", false)
		if err != nil {
			return err
		}
	}

	return nil
}
