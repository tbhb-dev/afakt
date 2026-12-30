// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The web UI's settings and its module.

package main

import (
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/modules/web"
	webserver "go.tbhb.dev/afakt/internal/modules/web/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/config"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

const (
	// Not the module's default of 8082, which is the present server's.
	defaultWebPort uint16 = 8093

	webOriginFlag  = "web-origin"
	webAddressFlag = "web-address"
	webPortFlag    = "web-port"

	webOriginEnv    = "AFAKT_NEXT_WEB_ORIGIN"
	webAddressesEnv = "AFAKT_NEXT_WEB_ADDRESSES"
	webPortEnv      = "AFAKT_NEXT_WEB_PORT"

	// The worker's table in the file that both programs read.
	workerTable = "worker"
)

var (
	errWebAddress = errors.New("must be an IP address")
	errWebPort    = errors.New("must be a port in 0..65535")
)

// configFile is what the server takes from the configuration files.
type configFile struct {
	Web web.Config `toml:"web"`
}

func addWebFlags(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.String(
		webOriginFlag, "",
		"Address of the web UI as people open it, without which there's none ("+
			webOriginEnv+")",
	)
	flags.StringArray(
		webAddressFlag, nil,
		"IP address of the web UI's listener, once for each, instead of 127.0.0.1 and ::1 ("+
			webAddressesEnv+")",
	)
	flags.Uint16(webPortFlag, defaultWebPort, "Port of the web UI ("+webPortEnv+")")
}

// webSettings returns what the web UI's listener reads: the defaults, then the files, the
// environment, and the changed flags, each over the one before.
func webSettings(flags *pflag.FlagSet, lookup func(string) (string, bool)) (web.Config, error) {
	file := configFile{Web: web.DefaultConfig()}
	file.Web.Port = defaultWebPort

	err := config.Loader{Folders: folders.Resolver{}}.LoadNext(&file, lookup, workerTable)
	if err != nil {
		return web.Config{}, fmt.Errorf("load configuration: %w", err)
	}

	cfg := file.Web

	err = checkWebForms(cfg)
	if err != nil {
		return web.Config{}, fmt.Errorf("config file: %w", err)
	}

	err = applyWebEnv(&cfg, lookup)
	if err != nil {
		return web.Config{}, err
	}

	err = applyWebFlags(&cfg, flags)
	if err != nil {
		return web.Config{}, err
	}

	err = cfg.Validate()
	if err != nil {
		return web.Config{}, fmt.Errorf("web UI: %w", err)
	}

	return cfg, nil
}

// applyWebEnv puts the variables that are set over cfg. An empty one counts as unset.
func applyWebEnv(cfg *web.Config, lookup func(string) (string, bool)) error {
	if origin := pickValue(false, "", webOriginEnv, lookup, ""); origin != "" {
		cfg.Origin = origin
	}

	if addresses := pickValue(false, "", webAddressesEnv, lookup, ""); addresses != "" {
		cfg.Addresses = strings.Split(addresses, ",")
	}

	if text := pickValue(false, "", webPortEnv, lookup, ""); text != "" {
		port, err := strconv.ParseUint(text, 10, 16)
		if err != nil {
			return fmt.Errorf("%s %q: %w", webPortEnv, text, errWebPort)
		}

		cfg.Port = uint16(port)
	}

	err := checkWebForms(*cfg)
	if err != nil {
		return fmt.Errorf("environment: %w", err)
	}

	return nil
}

// applyWebFlags puts the changed flags over cfg.
func applyWebFlags(cfg *web.Config, flags *pflag.FlagSet) error {
	var originErr, addressErr, portErr error

	if flags.Changed(webOriginFlag) {
		cfg.Origin, originErr = flags.GetString(webOriginFlag)
	}

	if flags.Changed(webAddressFlag) {
		cfg.Addresses, addressErr = flags.GetStringArray(webAddressFlag)
	}

	if flags.Changed(webPortFlag) {
		cfg.Port, portErr = flags.GetUint16(webPortFlag)
	}

	err := errors.Join(originErr, addressErr, portErr, checkWebForms(*cfg))
	if err != nil {
		return fmt.Errorf("flags: %w", err)
	}

	return nil
}

// checkWebForms refuses a value of a wrong form as soon as its layer sets it, even if a
// later layer replaces it, and also without an origin. Validate alone does neither.
func checkWebForms(cfg web.Config) error {
	for _, address := range cfg.Addresses {
		_, err := netip.ParseAddr(address)
		if err != nil {
			return fmt.Errorf("web.addresses %q: %w", address, errWebAddress)
		}
	}

	// Only the origin is left to check. A later layer can still fill an empty list.
	cfg.Addresses = []string{"127.0.0.1"}

	err := cfg.Validate()
	if err != nil {
		return fmt.Errorf("web UI: %w", err)
	}

	return nil
}

// newWebUI builds the web UI, without opening a port. It has no sign-in, so it only
// listens on loopback.
func newWebUI(log *slog.Logger, cfg web.Config) (*webserver.Module, error) {
	var rule config.Server

	rule.UnauthenticatedBinds = []string{"loopback"}

	module, err := webserver.New(webserver.Deps{
		Config:  cfg,
		Log:     log.With("listener", "web"),
		Permits: rule.Permits,
		Listen:  nil,
	})
	if err != nil {
		return nil, fmt.Errorf("build web UI: %w", err)
	}

	return module, nil
}
