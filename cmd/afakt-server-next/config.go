// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/modules/github"
	"go.tbhb.dev/afakt/internal/modules/web"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/service"
	"go.tbhb.dev/afakt/internal/platform/config"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

const (
	programName = "afakt-server-next"

	apiSocketFile  = "server.sock"
	linkSocketFile = "link.sock"

	defaultHealthAddress = "127.0.0.1:0"
	defaultLogLevel      = "info"
	defaultLogFormat     = "json"

	dataDirEnv           = "AFAKT_NEXT_STORAGE_ASSETS"
	healthAddressEnv     = "AFAKT_NEXT_HEALTH_ADDRESS"
	secretKeyFileEnv     = "AFAKT_NEXT_" + "SECRETS_KEY_FILE"
	logLevelEnv          = "AFAKT_NEXT_LOG_LEVEL"
	logFormatEnv         = "AFAKT_NEXT_LOG_FORMAT"
	webhookSecretFileEnv = "AFAKT_NEXT_WEBHOOKS_GITHUB_" + "SECRET_FILE"

	// The worker's table in the file that both programs read.
	workerTable = "worker"
)

var (
	errMissingDataDir = errors.New(
		"a data folder is required: pass --data-dir or set AFAKT_NEXT_STORAGE_ASSETS " +
			"to an absolute path",
	)
	errRelativeDataDir = errors.New("data folder must be an absolute path")
	errHealthAddress   = errors.New("health address must be IP:port with port in 0..65535")
	errLogLevel        = errors.New("log level must be debug, info, warn, or error")
	errLogFormat       = errors.New("log format must be json or text")
)

type serverConfig struct {
	dataDir       string
	healthAddress string
	secretKeyFile string
	logLevel      slog.Level
	logFormat     string
	github        github.Config

	// An outside Temporal. Without an address, the server runs its own.
	temporalAddress   string
	temporalNamespace string

	web    web.Config
	server serverSettings
}

// configFile is what the server takes from the configuration files.
type configFile struct {
	GitHub github.Config  `toml:"github"`
	Web    web.Config     `toml:"web"`
	Server serverSettings `toml:"server"`
}

func (c serverConfig) apiSocket() string  { return filepath.Join(c.dataDir, apiSocketFile) }
func (c serverConfig) linkSocket() string { return filepath.Join(c.dataDir, linkSocketFile) }

// load parses flags, environment variables, and configuration files. It returns
// showVersion as true when --version was passed.
//
// The data folder has no default. Today's server uses the default folder on
// people's computers, and its database has other migrations.
func load(proc cli.Process) (serverConfig, bool, error) {
	var (
		cfg              serverConfig
		showVersion      bool
		ran              bool
		rawDataDir       string
		rawHealth        string
		rawSecretKeyFile string
		rawLevel         string
		rawFormat        string
	)

	cmd := newRootCommand(
		&rawDataDir, &rawHealth, &rawSecretKeyFile, &rawLevel, &rawFormat, &showVersion,
	)
	cmd.SetOut(proc.Stdout)
	cmd.SetErr(proc.Stderr)
	cmd.SetFlagErrorFunc(cli.FlagErrorFunc)
	cmd.SetArgs(append([]string{}, proc.Args...))
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		ran = true

		if showVersion {
			return nil
		}

		loaded, err := resolveConfig(
			cmd, proc.LookupEnv, rawDataDir, rawHealth, rawSecretKeyFile, rawLevel, rawFormat,
		)
		if err != nil {
			return cmd.FlagErrorFunc()(cmd, err)
		}

		cfg = loaded

		return nil
	}

	err := service.RefuseCompletion(cmd, proc.Args)
	if err == nil {
		err = cmd.Execute()
	}

	if err != nil {
		return serverConfig{}, false, config.SafeFlagError(err)
	}

	if !ran {
		// --help exited cleanly without running RunE.
		return serverConfig{}, false, errHelpShown
	}

	return cfg, showVersion, nil
}

var errHelpShown = errors.New("help shown")

func newRootCommand(
	dataDir, healthAddress, secretKeyFile, logLevel, logFormat *string,
	showVersion *bool,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = programName
	cmd.Short = "Start the afakt server"
	cmd.Example = "  afakt-server-next --data-dir /var/lib/afakt-next"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true

	flags := cmd.Flags()
	flags.StringVar(dataDir, "data-dir", "", "Absolute data folder ("+dataDirEnv+", required)")
	flags.StringVar(
		healthAddress, "health-address", defaultHealthAddress,
		"Health listener IP:port ("+healthAddressEnv+")",
	)
	flags.StringVar(
		secretKeyFile, "secrets-key-file", "",
		"Path to the secret store key file ("+secretKeyFileEnv+")",
	)
	flags.StringVar(
		logLevel, "log-level", defaultLogLevel,
		"Log level: debug, info, warn, or error ("+logLevelEnv+")",
	)
	flags.StringVar(
		logFormat, "log-format", defaultLogFormat,
		"Log format: json or text ("+logFormatEnv+")",
	)
	flags.BoolVar(showVersion, "version", false, "Print the version")
	addTemporalFlags(cmd)
	addWebFlags(cmd)
	addServerFlags(cmd)

	return cmd
}

func resolveConfig(
	cmd *cobra.Command,
	lookup func(string) (string, bool),
	rawDataDir, rawHealth, rawSecretKeyFile, rawLevel, rawFormat string,
) (serverConfig, error) {
	flags := cmd.Flags()

	dataDir, err := resolveDataDir(flags.Changed("data-dir"), rawDataDir, lookup)
	if err != nil {
		return serverConfig{}, err
	}

	healthAddress := pickValue(
		flags.Changed("health-address"), rawHealth, healthAddressEnv, lookup, defaultHealthAddress,
	)

	err = validateHealthAddress(healthAddress)
	if err != nil {
		return serverConfig{}, err
	}

	level, format, err := resolveLogConfig(cmd, lookup, rawLevel, rawFormat)
	if err != nil {
		return serverConfig{}, err
	}

	file, err := loadConfigFile(lookup)
	if err != nil {
		return serverConfig{}, err
	}

	webUI, server, err := listenerSettings(file, flags, lookup)
	if err != nil {
		return serverConfig{}, err
	}

	cfg := serverConfig{
		dataDir:       dataDir,
		healthAddress: healthAddress,
		secretKeyFile: pickValue(
			flags.Changed("secrets-key-file"), rawSecretKeyFile, secretKeyFileEnv, lookup, "",
		),
		logLevel:  level,
		logFormat: format,
		github:    file.GitHub,

		temporalAddress: "", temporalNamespace: "", web: webUI, server: server,
	}
	cfg.temporalAddress, cfg.temporalNamespace = temporalSettings(cmd, lookup)

	err = errors.Join(
		config.CheckSocket(cfg.apiSocket()),
		config.CheckModelSocket(cfg.linkSocket()),
	)
	if err != nil {
		return serverConfig{}, fmt.Errorf("validate sockets: %w", err)
	}

	return cfg, nil
}

// listenerSettings returns the settings of the listeners that the files can set.
func listenerSettings(
	file configFile, flags *pflag.FlagSet, lookup func(string) (string, bool),
) (web.Config, serverSettings, error) {
	var (
		noWeb    web.Config
		noServer serverSettings
	)

	webUI, err := webSettings(file.Web, flags, lookup)
	if err != nil {
		return noWeb, noServer, err
	}

	server, err := resolveServerSettings(file.Server, flags, lookup)
	if err != nil {
		return noWeb, noServer, err
	}

	return webUI, server, nil
}

func resolveDataDir(
	changed bool, rawDataDir string, lookup func(string) (string, bool),
) (string, error) {
	dataDir := pickValue(changed, rawDataDir, dataDirEnv, lookup, "")
	if dataDir == "" {
		return "", errMissingDataDir
	}

	if !filepath.IsAbs(dataDir) {
		return "", fmt.Errorf("%w: %q", errRelativeDataDir, dataDir)
	}

	return filepath.Clean(dataDir), nil
}

func loadConfigFile(lookup folders.Lookup) (configFile, error) {
	file := configFile{
		GitHub: github.DefaultConfig(),
		Web:    web.DefaultConfig(),
		Server: defaultServerSettings(),
	}

	loader := config.Loader{Folders: folders.Resolver{}}

	err := loader.LoadNext(&file, lookup, workerTable)
	if err != nil {
		return configFile{}, fmt.Errorf("load server configuration: %w", err)
	}

	file.GitHub.WebhookSecretFile, _ = lookup(webhookSecretFileEnv)

	return file, nil
}

func resolveLogConfig(
	cmd *cobra.Command,
	lookup func(string) (string, bool),
	rawLevel, rawFormat string,
) (slog.Level, string, error) {
	flags := cmd.Flags()
	levelText := pickValue(
		flags.Changed("log-level"), rawLevel, logLevelEnv, lookup, defaultLogLevel,
	)

	level, err := parseLogLevel(levelText)
	if err != nil {
		return 0, "", err
	}

	format := strings.ToLower(pickValue(
		flags.Changed("log-format"), rawFormat, logFormatEnv, lookup, defaultLogFormat,
	))
	if format != "json" && format != "text" {
		return 0, "", fmt.Errorf("%w: %q", errLogFormat, format)
	}

	return level, format, nil
}

func pickValue(
	changed bool, flagValue, envName string, lookup func(string) (string, bool), fallback string,
) string {
	if changed {
		return flagValue
	}

	if lookup != nil {
		if value, ok := lookup(envName); ok && value != "" {
			return value
		}
	}

	return fallback
}

func validateHealthAddress(address string) error {
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: %q", errHealthAddress, address)
	}

	_, err = netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("%w: %q", errHealthAddress, address)
	}

	_, err = strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return fmt.Errorf("%w: %q", errHealthAddress, address)
	}

	return nil
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(raw) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("%w: %q", errLogLevel, raw)
	}
}
