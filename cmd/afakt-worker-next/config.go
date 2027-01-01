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

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/service"
	"go.tbhb.dev/afakt/internal/platform/config"
)

const (
	programName = "afakt-worker"

	defaultHealthAddress = "127.0.0.1:0"
	defaultLogLevel      = "info"
	defaultLogFormat     = "json"

	dataDirEnv       = "AFAKT_NEXT_STORAGE_ASSETS"
	linkSocketEnv    = "AFAKT_NEXT_LINK_SOCKET"
	keyInFileEnv     = "AFAKT_NEXT_WORKER_KEY_IN_FILE"
	vmImageEnv       = "AFAKT_NEXT_VM_IMAGE"
	healthAddressEnv = "AFAKT_NEXT_HEALTH_ADDRESS"
	logLevelEnv      = "AFAKT_NEXT_LOG_LEVEL"
	logFormatEnv     = "AFAKT_NEXT_LOG_FORMAT"
)

var (
	errHelpShown = errors.New("help shown")

	errMissingDataDir = errors.New(
		"a data folder is required: pass --data-dir or set AFAKT_NEXT_STORAGE_ASSETS " +
			"to an absolute path",
	)
	errRelativeDataDir = errors.New(
		"data folder must be an absolute path: pass --data-dir or set AFAKT_NEXT_STORAGE_ASSETS",
	)
	errRelativeLinkSocket = errors.New(
		"server link socket must be an absolute path: pass --link-socket or set AFAKT_NEXT_LINK_SOCKET",
	)
	errKeyInFile       = errors.New("AFAKT_NEXT_WORKER_KEY_IN_FILE must be true or false")
	errRelativeVMImage = errors.New(
		"VM image file must be an absolute path: pass --vm-image or set AFAKT_NEXT_VM_IMAGE",
	)
	errHealthAddress = errors.New("health address must be IP:port with port in 0..65535")
	errLogLevel      = errors.New("log level must be debug, info, warn, or error")
	errLogFormat     = errors.New("log format must be json or text")
)

type workerConfig struct {
	dataDir       string
	linkSocket    string // Empty without one: then a workload with a model account can't run here.
	vmImage       string
	keyInFile     bool
	healthAddress string
	logLevel      slog.Level
	logFormat     string
}

// adminSocket is the socket of the worker's own API, which join uses.
func (c workerConfig) adminSocket() string {
	return filepath.Join(c.dataDir, workloads.WorkerSocket)
}

type rawFlags struct {
	dataDir       string
	linkSocket    string
	vmImage       string
	keyInFile     bool
	healthAddress string
	logLevel      string
	logFormat     string
	showVersion   bool
}

// load parses flags and environment variables for afakt-worker. It returns
// showVersion as true when --version was passed.
//
// The data folder has no default. Nothing names a server: the worker gets one from
// afakt worker join.
func load(proc cli.Process) (workerConfig, bool, error) {
	var (
		cfg workerConfig
		raw rawFlags
		ran bool
		cmd = newRootCommand(&raw)
	)

	cmd.SetOut(proc.Stdout)
	cmd.SetErr(proc.Stderr)
	cmd.SetFlagErrorFunc(cli.FlagErrorFunc)
	cmd.SetArgs(append([]string{}, proc.Args...))
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		ran = true

		if raw.showVersion {
			return nil
		}

		loaded, err := resolveConfig(cmd, proc.LookupEnv, raw)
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
		return workerConfig{}, false, config.SafeFlagError(err)
	}

	if !ran {
		// --help exited cleanly without running RunE.
		return workerConfig{}, false, errHelpShown
	}

	return cfg, raw.showVersion, nil
}

func newRootCommand(raw *rawFlags) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = programName
	cmd.Short = "Start the afakt worker"
	cmd.Example = "  afakt-worker --data-dir /var/lib/afakt-worker\n" +
		"  afakt-worker --data-dir /var/lib/afakt-worker --link-socket /var/lib/afakt/link.sock"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true

	flags := cmd.Flags()
	flags.StringVar(&raw.dataDir, "data-dir", "", "Absolute data folder ("+dataDirEnv+", required)")
	flags.StringVar(
		&raw.linkSocket, "link-socket", "",
		"Absolute path to the server's link.sock, for workloads with a model account on the "+
			"server's computer ("+linkSocketEnv+")",
	)
	flags.BoolVar(&raw.keyInFile, "key-in-file", false,
		"Keep the worker's lasting key as a file in the data folder ("+keyInFileEnv+")")
	flags.StringVar(
		&raw.vmImage, "vm-image", "",
		"Absolute path to a local VM image archive ("+vmImageEnv+")",
	)
	flags.StringVar(
		&raw.healthAddress, "health-address", defaultHealthAddress,
		"Health listener IP:port ("+healthAddressEnv+")",
	)
	flags.StringVar(
		&raw.logLevel, "log-level", defaultLogLevel,
		"Log level: debug, info, warn, or error ("+logLevelEnv+")",
	)
	flags.StringVar(
		&raw.logFormat, "log-format", defaultLogFormat,
		"Log format: json or text ("+logFormatEnv+")",
	)
	flags.BoolVar(&raw.showVersion, "version", false, "Print the version")

	return cmd
}

func resolveConfig(
	cmd *cobra.Command,
	lookup func(string) (string, bool),
	raw rawFlags,
) (workerConfig, error) {
	flags := cmd.Flags()

	dataDir, linkSocket, err := resolvePaths(
		flags.Changed("data-dir"), flags.Changed("link-socket"), lookup, raw,
	)
	if err != nil {
		return workerConfig{}, err
	}

	keyInFile, err := resolveKeyInFile(flags.Changed("key-in-file"), lookup, raw.keyInFile)
	if err != nil {
		return workerConfig{}, err
	}

	vmImage, err := resolveVMImage(flags.Changed("vm-image"), lookup, raw.vmImage)
	if err != nil {
		return workerConfig{}, err
	}

	healthAddress := pickValue(
		flags.Changed("health-address"), raw.healthAddress, healthAddressEnv, lookup,
		defaultHealthAddress,
	)

	err = validateHealthAddress(healthAddress)
	if err != nil {
		return workerConfig{}, err
	}

	level, format, err := resolveLogSettings(
		flags.Changed("log-level"), flags.Changed("log-format"), lookup, raw,
	)
	if err != nil {
		return workerConfig{}, err
	}

	return workerConfig{
		dataDir:       dataDir,
		linkSocket:    linkSocket,
		vmImage:       vmImage,
		keyInFile:     keyInFile,
		healthAddress: healthAddress,
		logLevel:      level,
		logFormat:     format,
	}, nil
}

func resolvePaths(
	dataDirChanged, linkChanged bool,
	lookup func(string) (string, bool),
	raw rawFlags,
) (string, string, error) {
	dataDir := pickValue(dataDirChanged, raw.dataDir, dataDirEnv, lookup, "")
	if dataDir == "" {
		return "", "", errMissingDataDir
	}

	if !filepath.IsAbs(dataDir) {
		return "", "", fmt.Errorf("%w: %q", errRelativeDataDir, dataDir)
	}

	dataDir = filepath.Clean(dataDir)

	err := config.CheckSocket(filepath.Join(dataDir, workloads.WorkerSocket))
	if err != nil {
		return "", "", fmt.Errorf(
			"validate the worker's socket (set --data-dir or %s to a shorter path): %w",
			dataDirEnv, err,
		)
	}

	linkSocket := pickValue(linkChanged, raw.linkSocket, linkSocketEnv, lookup, "")
	if linkSocket == "" {
		return dataDir, "", nil
	}

	if !filepath.IsAbs(linkSocket) {
		return "", "", fmt.Errorf("%w: %q", errRelativeLinkSocket, linkSocket)
	}

	cleanedSocket := filepath.Clean(linkSocket)

	err = config.CheckSocket(cleanedSocket)
	if err != nil {
		return "", "", fmt.Errorf(
			"validate link socket (set --link-socket or %s to a shorter absolute path): %w",
			linkSocketEnv, err,
		)
	}

	return dataDir, cleanedSocket, nil
}

func resolveKeyInFile(
	changed bool, lookup func(string) (string, bool), flag bool,
) (bool, error) {
	text := pickValue(changed, strconv.FormatBool(flag), keyInFileEnv, lookup, "false")

	set, err := strconv.ParseBool(text)
	if err != nil {
		return false, fmt.Errorf("%w: %q", errKeyInFile, text)
	}

	return set, nil
}

func resolveVMImage(
	changed bool, lookup func(string) (string, bool), rawImage string,
) (string, error) {
	image := pickValue(changed, rawImage, vmImageEnv, lookup, "")
	if image == "" {
		return "", nil
	}

	if !filepath.IsAbs(image) {
		return "", fmt.Errorf("%w: %q", errRelativeVMImage, image)
	}

	return filepath.Clean(image), nil
}

func resolveLogSettings(
	levelChanged, formatChanged bool,
	lookup func(string) (string, bool),
	raw rawFlags,
) (slog.Level, string, error) {
	levelText := pickValue(levelChanged, raw.logLevel, logLevelEnv, lookup, defaultLogLevel)

	level, err := parseLogLevel(levelText)
	if err != nil {
		return 0, "", err
	}

	format := strings.ToLower(
		pickValue(formatChanged, raw.logFormat, logFormatEnv, lookup, defaultLogFormat),
	)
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
