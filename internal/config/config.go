// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Config holds the server settings, port and its origin. Zero requests a free port.
type Config struct {
	Addresses

	Folders Folders

	Port   uint16
	Source string
	Server Server

	PostgresPasswordFile, NATSCredsFile string
}

var _ error = (*fs.PathError)(nil)

var errCommittedServer = errors.New("committed config cannot set listeners or service addresses")

func defaults(defaultPort uint16) Config {
	var folders Folders

	return Config{
		Folders:         folders,
		TemporalAddress: "", TemporalNamespace: "", PostgresURL: "", NATSURL: "",
		PostgresPasswordFile: "",
		NATSCredsFile:        "",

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

// LoadFlags resolves settings from flags the caller explicitly set, keyed without
// leading dashes. It emits no parser diagnostics.
func LoadFlags(
	changed map[string]string,
	lookup func(string) (string, bool),
	defaultPort uint16,
	_ io.Writer,
) (Config, error) {
	cfg := defaults(defaultPort)

	var invalid error

	for _, setting := range cfg.addressSettings() {
		if value, ok := changed[setting.name]; ok {
			invalid = checkAddress(invalid, setting.name, value)
		}
	}

	return cfg.load(changed, lookup, invalid)
}

func (c *Config) load(
	changed map[string]string,
	lookup func(string) (string, bool),
	invalid error,
) (Config, error) {
	skip, err := skipUserConfig(changed, lookup)
	if err != nil {
		return Config{}, err
	}

	err = c.files(lookup, skip)
	if err != nil {
		return Config{}, err
	}

	c.Folders = ResolveFolders(lookup, c.Folders.Assets)

	raw, present := lookup("AFAKT_PORT")

	source := "AFAKT_PORT"
	if value, ok := changed["port"]; ok {
		raw, present, source = value, true, "--port"
	}

	if present {
		n, err := strconv.ParseUint(raw, 10, 16)
		if err != nil {
			return Config{}, fmt.Errorf("%s must be a port in 0..65535: %w", source, err)
		}

		c.Port, c.Source = uint16(n), source
	}

	for _, setting := range c.addressSettings() {
		if value, ok := changed[setting.name]; ok {
			*setting.dest = value
		} else if value, ok := lookup(setting.env); ok {
			*setting.dest = value
		}
	}

	c.PostgresPasswordFile, _ = lookup("AFAKT_POSTGRES_PASSWORD_FILE")
	c.NATSCredsFile, _ = lookup("AFAKT_NATS_CREDS_FILE")

	if invalid != nil {
		return Config{}, invalid
	}

	return *c, nil
}

func skipUserConfig(changed map[string]string, lookup func(string) (string, bool)) (bool, error) {
	value, present := changed["no-user-config"]
	source := "--no-user-config"

	if !present {
		value, present = lookup("AFAKT_NO_USER_CONFIG")
		source = "AFAKT_NO_USER_CONFIG"
	}

	if !present {
		return false, nil
	}

	skip, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s: %w", source, err)
	}

	return skip, nil
}

var errInvalidFlag = errors.New("invalid flag or value")

// SafeFlagError keeps credential hints without the values quoted by flag parsers.
func SafeFlagError(err error) error {
	for _, hint := range []error{errPostgres, errNATS} {
		if errors.Is(err, hint) {
			return hint
		}
	}

	if strings.ContainsAny(err.Error(), "@?#") {
		return errInvalidFlag
	}

	return err
}

// CheckAddressFlag checks a single flag occurrence without quoting its value.
func CheckAddressFlag(name, value string) error { return checkAddress(nil, name, value) }

func checkAddress(invalid error, name, value string) error {
	switch {
	case name == "postgres-url" && value != "":
		return errors.Join(invalid, checkPostgresURL(value))
	case name == "nats-url" && strings.ContainsAny(value, "@?#"):
		return errNATS
	default:
		return invalid
	}
}

type addressSetting struct {
	name, env string
	dest      *string
}

func (c *Config) addressSettings() []addressSetting {
	return []addressSetting{
		{"temporal-address", "AFAKT_TEMPORAL_ADDRESS", &c.TemporalAddress},
		{"temporal-namespace", "AFAKT_TEMPORAL_NAMESPACE", &c.TemporalNamespace},
		{"postgres-url", "AFAKT_POSTGRES_URL", &c.PostgresURL},
		{"nats-url", "AFAKT_NATS_URL", &c.NATSURL},
	}
}

const configEnv = "AFAKT_CONFIG"

func (c *Config) files(lookup func(string) (string, bool), skip bool) error {
	if path, _ := lookup(configEnv); path != "" {
		return c.read(path, configEnv, false)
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

func (c *Config) read(path, source string, committed bool) error {
	data, err := os.ReadFile(path) // #nosec G304 -- Config paths are selected by the operator.
	if source != configEnv && errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return configReadError(source, err)
	}

	var file struct {
		*Addresses

		Server  *Server  `toml:"server"`
		Storage *storage `toml:"storage"`
		Port    *uint16  `toml:"port"`
	}

	if !committed {
		file.Addresses = &c.Addresses
		file.Server = &c.Server
	}

	err = toml.NewDecoder(bytes.NewReader(data)).
		DisallowUnknownFields().
		Decode(&file)
	if err != nil {
		return fmt.Errorf("config file (%s): expected port = 0..65535: %w", source, err)
	}

	if committed && (file.Server != nil || file.Addresses != nil) {
		return fmt.Errorf("config file (%s): %w", source, errCommittedServer)
	}

	if file.Port != nil {
		c.Port, c.Source = *file.Port, path
	}

	return c.setAssets(file.Storage, source, committed)
}

func configReadError(source string, err error) error {
	// The path may contain credentials. Keep only the OS reason.
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		err = pathErr.Err
	}

	return fmt.Errorf("could not read config file (%s): %w", source, err)
}

func (c *Config) host(lookup func(string) (string, bool)) error {
	if runtime.GOOS == "darwin" {
		home, _ := lookup("HOME")
		if !filepath.IsAbs(home) {
			return fmt.Errorf("no absolute HOME: %w", os.ErrInvalid)
		}

		const file = "Library/Application Support/dev.afakt/config.toml"

		err := c.read("/"+file, "host", false)
		if err != nil {
			return err
		}

		return c.read(filepath.Join(home, file), "host", false)
	}

	dirs, _ := lookup("XDG_CONFIG_DIRS")
	for _, system := range systemDirs(dirs) {
		err := c.read(filepath.Join(system, "afakt", "config.toml"), "host", false)
		if err != nil {
			return err
		}
	}

	user, _ := lookup("XDG_CONFIG_HOME")
	if !filepath.IsAbs(user) {
		home, _ := lookup("HOME")
		user = filepath.Join(home, ".config")
	}

	if filepath.IsAbs(user) {
		err := c.read(filepath.Join(user, "afakt", "config.toml"), "host", false)
		if err != nil {
			return err
		}
	}

	return nil
}

// Addresses selects external services. Empty addresses preserve local startup.
type Addresses struct {
	TemporalAddress   string `toml:"temporal_address"`
	TemporalNamespace string `toml:"temporal_namespace"`
	PostgresURL       string `toml:"postgres_url"`
	NATSURL           string `toml:"nats_url"`
}

var (
	errPostgres = errors.New("--postgres-url rejects passwords, use AFAKT_POSTGRES_PASSWORD_FILE")
	errNATS     = errors.New("--nats-url rejects credentials, use AFAKT_NATS_CREDS_FILE")
)

func checkPostgresURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") ||
		parsed.Opaque != "" {
		return errPostgres
	}

	_, password := parsed.User.Password()

	query, err := url.ParseQuery(parsed.RawQuery)
	if password || err != nil {
		return errPostgres
	}

	for key := range query {
		switch strings.ToLower(key) {
		case "password", "passfile", "sslpassword", "sslkey", "service", "servicefile":
			return errPostgres
		}
	}

	return nil
}

// systemDirs returns the least important file first so later reads win.
func systemDirs(raw string) []string {
	var dirs []string

	for dir := range strings.SplitSeq(raw, ":") {
		if filepath.IsAbs(dir) {
			dirs = append(dirs, dir)

			if !linuxFolders {
				break
			}
		}
	}

	if len(dirs) == 0 {
		return []string{"/etc/xdg"}
	}

	slices.Reverse(dirs)

	return dirs
}

type storage struct {
	Assets *string `toml:"assets"`
}

func (c *Config) setAssets(section *storage, source string, committed bool) error {
	if section == nil {
		return nil
	}

	if runtime.GOOS == "darwin" {
		if committed {
			return fmt.Errorf("%s: storage needs private config: %w", source, os.ErrInvalid)
		}

		if section.Assets != nil {
			c.Folders.Assets = *section.Assets
		}

		return nil
	}

	if committed || !linuxFolders {
		return fmt.Errorf("%s: storage needs private Linux config: %w", source, os.ErrInvalid)
	}

	if assets := section.Assets; assets != nil {
		if !filepath.IsAbs(*assets) {
			return fmt.Errorf("%s: storage.assets must be absolute: %w", source, os.ErrInvalid)
		}

		c.Folders.Assets = *assets
	}

	return nil
}
