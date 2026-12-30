// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

// Config holds the server settings, port and its origin, and the version of the
// program. Zero requests a free port.
type Config struct {
	Addresses

	Folders folders.Folders

	Port       uint16
	Source     string
	WorkerName string
	Server     Server
	Worker     Worker

	Version string

	PostgresPasswordFile, NATSCredsFile, WebhookSecretFile string

	// SecretKeyFile has the key of the store for secrets in the database. Without
	// it, the server keeps them in the system's store.
	SecretKeyFile string
}

var _ error = (*fs.PathError)(nil)

var (
	errCommittedServer = errors.New("committed config cannot set listeners or service addresses")
	errWorkerName      = errors.New("--name must match ^[a-z][a-z0-9-]{0,62}$")
	errWorkerTemporal  = errors.New("--name requires --temporal-address and --temporal-namespace")
	errWorkerAddress   = errors.New("--name requires --temporal-address")
	errWorkerNamespace = errors.New("--name requires --temporal-namespace")
)

var workerName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// validWorkerName says whether name can be a worker's, as errWorkerName puts it.
func validWorkerName(name string) bool { return workerName.MatchString(name) }

const (
	webPort     = 8082 // The web UI's default, beside 8080 and 8081.
	webhookPort = 8084 // 8083 is for artifacts.localhost.
)

func defaults(defaultPort uint16) Config {
	var paths folders.Folders

	return Config{
		Folders:         paths,
		TemporalAddress: "", TemporalNamespace: "", PostgresURL: "", NATSURL: "",
		PostgresDirectURL: "", PostgresPasswordFile: "",
		NATSCredsFile:     "",
		WebhookSecretFile: "",
		SecretKeyFile:     "",
		Version:           "",

		Port:       defaultPort,
		Source:     "default",
		WorkerName: "",
		Worker:     defaultWorker(),
		Server: Server{
			Socket:               "",
			API:                  "127.0.0.1",
			UnauthenticatedBinds: []string{"loopback", "unix", "100.64.0.0/10"},
			WebOrigin:            "",
			WebAddresses:         []string{"127.0.0.1", "::1"}, // Browsers try both.
			WebPort:              webPort,
			WebhookAddress:       "",
			WebhookPort:          webhookPort,
		},
	}
}

// Resolver finds the folders and config files of a system.
type Resolver interface {
	Resolve(
		lookup folders.Lookup, assets folders.Assets, includeLocal bool,
	) (folders.Folders, error)
	Local(
		ctx context.Context, lookup folders.Lookup, assets folders.Assets,
	) (folders.Folders, error)
	HostConfigFiles(lookup folders.Lookup, family string) ([]string, error)
	AllowRelativeAssets() bool
}

// Loader reads settings from the files that its driver finds.
type Loader struct {
	Folders Resolver
}

// LoadFlags resolves settings with the driver of this system. It emits no parser
// diagnostics.
func LoadFlags(
	changed map[string]string,
	lookup func(string) (string, bool),
	defaultPort uint16,
	_ io.Writer,
) (Config, error) {
	return Loader{Folders: folders.Resolver{}}.LoadFlags(changed, lookup, defaultPort)
}

// LoadFlags resolves settings from flags the caller explicitly set, keyed without
// leading dashes.
func (l Loader) LoadFlags(
	changed map[string]string,
	lookup func(string) (string, bool),
	defaultPort uint16,
) (Config, error) {
	cfg := defaults(defaultPort)

	var invalid error

	for _, setting := range cfg.addressSettings() {
		if value, ok := changed[setting.name]; ok {
			invalid = checkAddress(invalid, setting.name, value)
		}
	}

	err := l.loadFolders(&cfg, changed, lookup)
	if err != nil {
		return Config{}, err
	}

	return cfg.load(changed, lookup, invalid)
}

func (c *Config) load(
	changed map[string]string,
	lookup func(string) (string, bool),
	invalid error,
) (Config, error) {
	raw, present := lookup("AFAKT_SERVER_PORT")

	source := "AFAKT_SERVER_PORT"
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
	c.NATSCredsFile, _ = lookup("AFAKT_NATS_CREDENTIALS_FILE")
	c.WebhookSecretFile, _ = lookup("AFAKT_WEBHOOKS_GITHUB_SECRET_FILE")
	c.SecretKeyFile, _ = lookup("AFAKT_SECRET_KEY_FILE")

	if name, ok := changed["name"]; ok {
		invalid = c.loadWorkerName(invalid, name)
	}

	if invalid != nil {
		return Config{}, invalid
	}

	return *c, nil
}

func (c *Config) loadWorkerName(invalid error, name string) error {
	switch {
	case !validWorkerName(name):
		return errors.Join(invalid, errWorkerName)
	case c.TemporalAddress == "" && c.TemporalNamespace == "":
		return errors.Join(invalid, errWorkerTemporal)
	case c.TemporalAddress == "":
		return errors.Join(invalid, errWorkerAddress)
	case c.TemporalNamespace == "":
		return errors.Join(invalid, errWorkerNamespace)
	}

	c.WorkerName = name

	return invalid
}

func (l Loader) loadFolders(
	cfg *Config,
	changed map[string]string,
	lookup func(string) (string, bool),
) error {
	skip, err := skipUserConfig(changed, lookup)
	if err != nil {
		return err
	}

	err = l.files(cfg, lookup, skip)
	if err != nil {
		return err
	}

	// Before the default socket, which depends on the allowlist that wins.
	overrideServer(&cfg.Server, lookup)

	override, _ := lookup(assetsEnv)
	assets := folders.Assets{File: cfg.Folders.Assets, Env: override}

	cfg.Folders, err = l.Folders.Resolve(lookup, assets, false)
	if err != nil {
		return err
	}

	if cfg.Server.Socket == "" && slices.Contains(cfg.Server.UnauthenticatedBinds, "unix") {
		cfg.Server.Socket = cfg.Folders.Socket
	}

	return nil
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

var (
	errInvalidFlag = errors.New("invalid flag or value")
	imageDigest    = regexp.MustCompile(`@sha256:[0-9a-f]{64}\b`)
)

// SafeFlagError keeps credential hints without the values quoted by flag parsers.
func SafeFlagError(err error) error {
	for _, hint := range []error{errPostgres, errNATS} {
		if errors.Is(err, hint) {
			return hint
		}
	}

	if strings.ContainsAny(imageDigest.ReplaceAllString(err.Error(), ""), "@?#") {
		return errInvalidFlag
	}

	return err
}

// CheckAddressFlag checks a single flag occurrence without quoting its value.
func CheckAddressFlag(name, value string) error { return checkAddress(nil, name, value) }

func checkAddress(invalid error, name, value string) error {
	switch {
	case strings.HasPrefix(name, "postgres-") && value != "":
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
		{"postgres-direct-url", "AFAKT_POSTGRES_DIRECT_URL", &c.PostgresDirectURL},
	}
}

const configEnv = "AFAKT_CONFIG"

func (l Loader) files(cfg *Config, lookup func(string) (string, bool), skip bool) error {
	if path, _ := lookup(configEnv); path != "" {
		return l.read(cfg, path, configEnv, false)
	}

	if !skip {
		err := l.host(lookup, "afakt", func(path string) error {
			return l.read(cfg, path, "host", false)
		})
		if err != nil {
			return err
		}
	}

	root, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("working directory: %w", err)
	}

	return l.repository(cfg, root)
}

// host reads the least important file first, so that later ones win.
func (l Loader) host(lookup folders.Lookup, family string, load func(string) error) error {
	paths, err := l.Folders.HostConfigFiles(lookup, family)
	if err != nil {
		return err
	}

	for _, path := range paths {
		err = load(path)
		if err != nil {
			return err
		}
	}

	return nil
}

func read(path, source string, optional bool, load func([]byte) error) error {
	data, err := os.ReadFile(path) // #nosec G304 -- Config paths are selected by the operator.
	if optional && errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return configReadError(source, err)
	}

	return load(data)
}

func (l Loader) read(cfg *Config, path, source string, committed bool) error {
	return read(path, source, source != configEnv, func(data []byte) error {
		return l.decode(cfg, data, path, source, committed)
	})
}

func (l Loader) decode(cfg *Config, data []byte, path, source string, committed bool) error {
	var file struct {
		*Addresses

		Server  *Server  `toml:"server"`
		Storage *storage `toml:"storage"`
		Port    *uint16  `toml:"port"`
		Worker  *Worker  `toml:"worker"`
	}

	if !committed {
		file.Addresses = &cfg.Addresses
		file.Server = &cfg.Server
		file.Worker = &cfg.Worker
	}

	err := strictDecoder(data).Decode(&file)
	if err != nil {
		return decodeError(source, err)
	}

	listeners := file.Server != nil || file.Addresses != nil

	err = cfg.checkTables(committed, listeners, file.Worker != nil)
	if err != nil {
		return fmt.Errorf("config file (%s): %w", source, err)
	}

	if file.Port != nil {
		cfg.Port, cfg.Source = *file.Port, path
	}

	return l.setAssets(cfg, file.Storage, source, committed)
}

func strictDecoder(data []byte) *toml.Decoder {
	return toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields()
}

func configReadError(source string, err error) error {
	// The path may contain credentials. Keep only the OS reason.
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		err = pathErr.Err
	}

	return fmt.Errorf("could not read config file (%s): %w", source, err)
}

// Addresses selects external services. Empty addresses preserve local startup.
type Addresses struct {
	TemporalAddress   string `toml:"temporal_address"`
	TemporalNamespace string `toml:"temporal_namespace"`
	PostgresURL       string `toml:"postgres_url"`
	NATSURL           string `toml:"nats_url"`
	// PostgresDirectURL reaches the database of PostgresURL without a pooler.
	PostgresDirectURL string `toml:"postgres_direct_url"`
}

var (
	errPostgres = errors.New("--postgres-url and --postgres-direct-url reject passwords, " +
		"use AFAKT_POSTGRES_PASSWORD_FILE")
	errNATS = errors.New("--nats-url rejects credentials, use AFAKT_NATS_CREDENTIALS_FILE")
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

type storage struct {
	Assets *string `toml:"assets"`
}

func (l Loader) setAssets(cfg *Config, section *storage, source string, committed bool) error {
	if section == nil {
		return nil
	}

	if committed {
		return fmt.Errorf("%s: storage needs private config: %w", source, os.ErrInvalid)
	}

	if section.Assets == nil {
		return nil
	}

	if !l.Folders.AllowRelativeAssets() && !filepath.IsAbs(*section.Assets) {
		return fmt.Errorf("%s: storage.assets must be absolute: %w", source, os.ErrInvalid)
	}

	cfg.Folders.Assets = *section.Assets

	return nil
}
