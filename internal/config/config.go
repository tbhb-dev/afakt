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

// Config holds the server settings, port and its origin. Zero requests a free port.
type Config struct {
	Port   uint16
	Source string
	Server Server
}

var errCommittedServer = errors.New("committed config cannot set server listeners")

var errArguments = errors.New("unexpected positional arguments")

func defaults(defaultPort uint16) Config {
	return Config{
		Port:   defaultPort,
		Source: "default",
		Server: Server{
			Socket:               "",
			Gateway:              "",
			Preview:              "",
			API:                  "127.0.0.1",
			UnauthenticatedBinds: []string{"loopback", "unix", "100.64.0.0/10"},
		},
	}
}

// Load resolves the port from defaults, TOML files, environment and explicit flags.
func Load(
	args []string,
	lookup func(string) (string, bool),
	defaultPort uint16,
	output io.Writer,
) (Config, error) {
	flags := flag.NewFlagSet("afakt", flag.ContinueOnError)
	flags.SetOutput(output)
	port := flags.String("port", "", "service port (0 chooses a free port)")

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

	cfg := defaults(defaultPort)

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

		cfg.Port, cfg.Source = uint16(n), source
	}

	return cfg, nil
}

func (c *Config) files(lookup func(string) (string, bool), skip bool) error {
	if path, _ := lookup("AFAKT_CONFIG"); path != "" {
		return c.read(path, true, false)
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

func (c *Config) read(path string, required, committed bool) error {
	data, err := os.ReadFile(path) // #nosec G304 -- Config paths are selected by the operator.
	if !required && errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}

	var file struct {
		Server *Server `toml:"server"`
		Port   *uint16 `toml:"port"`
	}

	if !committed {
		file.Server = &c.Server
	}

	err = toml.NewDecoder(bytes.NewReader(data)).
		DisallowUnknownFields().
		Decode(&file)
	if err != nil {
		return fmt.Errorf("%s (expected port = 0..65535): %w", path, err)
	}

	if committed && file.Server != nil {
		return fmt.Errorf("%s: %w", path, errCommittedServer)
	}

	if file.Port != nil {
		c.Port, c.Source = *file.Port, path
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

	err := c.read(filepath.Join(system, "afakt", "config.toml"), false, false)
	if err != nil {
		return err
	}

	user, _ := lookup("XDG_CONFIG_HOME")
	if !filepath.IsAbs(user) {
		home, _ := lookup("HOME")
		user = filepath.Join(home, ".config")
	}

	if filepath.IsAbs(user) {
		err := c.read(filepath.Join(user, "afakt", "config.toml"), false, false)
		if err != nil {
			return err
		}
	}

	return nil
}
