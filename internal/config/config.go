// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Config holds the resolved loopback port and its origin. Zero requests a free port.
type Config struct {
	Port   uint16
	Source string
}

var errArguments = errors.New("unexpected positional arguments")

// Load resolves the port from defaults, TOML files, environment and explicit flags.
func Load(
	args []string,
	lookup func(string) (string, bool),
	defaultPort uint16,
	output io.Writer,
) (Config, error) {
	flags := flag.NewFlagSet("afakt", flag.ContinueOnError)
	flags.SetOutput(output)
	port := flags.String("port", "", "localhost port (0 chooses a free port)")

	skip := flags.Bool("no-user-config", false, "skip system and user config")

	err := flags.Parse(args)
	if err != nil {
		return Config{}, fmt.Errorf("parse flags: %w", err)
	}

	if flags.NArg() != 0 {
		return Config{}, errArguments
	}

	changed := map[string]bool{}

	flags.Visit(func(f *flag.Flag) { changed[f.Name] = true })

	if value, ok := lookup("AFAKT_NO_USER_CONFIG"); ok && !changed["no-user-config"] {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, fmt.Errorf("AFAKT_NO_USER_CONFIG: %w", err)
		}

		*skip = parsed
	}

	cfg := Config{Port: defaultPort, Source: "default"}

	err = cfg.files(lookup, *skip)
	if err != nil {
		return Config{}, err
	}

	raw, present := lookup("AFAKT_PORT")

	source := "AFAKT_PORT"
	if changed["port"] {
		raw, present, source = *port, true, "--port"
	}

	if present {
		n, err := strconv.ParseUint(raw, 10, 16)
		if err != nil {
			return Config{}, fmt.Errorf("%s must be a port in 0..65535: %w", source, err)
		}

		cfg = Config{Port: uint16(n), Source: source}
	}

	return cfg, nil
}

func (c *Config) files(lookup func(string) (string, bool), skip bool) error {
	if path, _ := lookup("AFAKT_CONFIG"); path != "" {
		return c.read(path, true)
	}

	if !skip {
		err := c.host(lookup)
		if err != nil {
			return err
		}
	}

	root, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("working directory: %w", err)
	}

	return c.repository(root)
}

func (c *Config) read(path string, required bool) error {
	data, err := os.ReadFile(path) // #nosec G304 -- Config paths are selected by the operator.
	if !required && errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	// Port is safe in committed files. No other key is accepted in any layer.
	var file struct {
		Port *uint16 `toml:"port"`
	}

	err = toml.NewDecoder(bytes.NewReader(data)).
		DisallowUnknownFields().
		Decode(&file)
	if err != nil {
		return fmt.Errorf("%s (expected port = 0..65535): %w", path, err)
	}

	if file.Port != nil {
		*c = Config{Port: *file.Port, Source: path}
	}

	return nil
}

func (c *Config) host(lookup func(string) (string, bool)) error {
	dirs, _ := lookup("XDG_CONFIG_DIRS")
	system := "/etc/xdg"

	for dir := range strings.SplitSeq(dirs, ":") {
		if filepath.IsAbs(dir) {
			system = dir

			break
		}
	}

	err := c.read(filepath.Join(system, "afakt", "config.toml"), false)
	if err != nil {
		return err
	}

	user, _ := lookup("XDG_CONFIG_HOME")
	if !filepath.IsAbs(user) {
		home, _ := lookup("HOME")
		user = filepath.Join(home, ".config")
	}

	if filepath.IsAbs(user) {
		err := c.read(filepath.Join(user, "afakt", "config.toml"), false)
		if err != nil {
			return err
		}
	}

	return nil
}
