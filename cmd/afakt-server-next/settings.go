// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The settings of the table [server]: the trust domain and the worker API's listener.

package main

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/modules/identity"
)

const (
	trustDomainFlag      = "trust-domain"
	workerAPIOriginFlag  = "worker-api-origin"
	workerAPIAddressFlag = "worker-api-address"
	workerAPIPortFlag    = "worker-api-port"

	trustDomainEnv        = "AFAKT_NEXT_SERVER_TRUST_DOMAIN"
	workerAPIOriginEnv    = "AFAKT_NEXT_SERVER_WORKER_API_ORIGIN"
	workerAPIAddressesEnv = "AFAKT_NEXT_SERVER_WORKER_API_ADDRESSES"
	workerAPIPortEnv      = "AFAKT_NEXT_SERVER_WORKER_API_PORT"

	defaultWorkerAPIPort = 9440
)

var (
	errWorkerAPIOrigin = errors.New(
		"must be https, a host, and perhaps a port, and nothing else",
	)
	errWorkerAPIAddress   = errors.New("must be an IP address")
	errNoWorkerAPIAddress = errors.New(
		"server.worker_api_addresses is empty, so the worker API would listen nowhere",
	)
	errWorkerAPIPort = errors.New("must be a port in 0..65535")
)

// serverSettings is the table [server].
type serverSettings struct {
	// TrustDomain is the name in each identity. Empty means that the server makes one.
	TrustDomain string `toml:"trust_domain"`
	// WorkerAPIOrigin is the address that workers use. Without it, there's no worker
	// API, and the server never starts the authority.
	WorkerAPIOrigin    string   `toml:"worker_api_origin"`
	WorkerAPIAddresses []string `toml:"worker_api_addresses"`
	WorkerAPIPort      uint16   `toml:"worker_api_port"`
}

func defaultServerSettings() serverSettings {
	return serverSettings{
		TrustDomain:        identity.DefaultConfig().TrustDomain,
		WorkerAPIOrigin:    "",
		WorkerAPIAddresses: []string{"127.0.0.1", "::1"},
		WorkerAPIPort:      defaultWorkerAPIPort,
	}
}

func addServerFlags(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.String(
		trustDomainFlag, "",
		"Name in each identity, instead of one that the server makes ("+trustDomainEnv+")",
	)
	flags.String(
		workerAPIOriginFlag, "",
		"Address of the worker API as workers use it, without which there's none ("+
			workerAPIOriginEnv+")",
	)
	flags.StringArray(
		workerAPIAddressFlag, nil,
		"IP address of the worker API's listener, once for each, instead of 127.0.0.1 and ::1 ("+
			workerAPIAddressesEnv+")",
	)
	flags.Uint16(
		workerAPIPortFlag, defaultWorkerAPIPort,
		"Port of the worker API ("+workerAPIPortEnv+")",
	)
}

// resolveServerSettings returns the file's values (over the defaults), then the
// environment, and the changed flags, each over the one before.
func resolveServerSettings(
	settings serverSettings, flags *pflag.FlagSet, lookup func(string) (string, bool),
) (serverSettings, error) {
	var none serverSettings

	err := checkServerForms(settings)
	if err != nil {
		return none, fmt.Errorf("config file: %w", err)
	}

	err = applyServerEnv(&settings, lookup)
	if err != nil {
		return none, err
	}

	err = applyServerFlags(&settings, flags)
	if err != nil {
		return none, err
	}

	if settings.WorkerAPIOrigin != "" && len(settings.WorkerAPIAddresses) == 0 {
		return none, errNoWorkerAPIAddress
	}

	return settings, nil
}

// applyServerEnv puts the variables that are set over settings. An empty one counts as
// unset.
func applyServerEnv(settings *serverSettings, lookup func(string) (string, bool)) error {
	settings.TrustDomain = pickValue(false, "", trustDomainEnv, lookup, settings.TrustDomain)
	settings.WorkerAPIOrigin = pickValue(
		false, "", workerAPIOriginEnv, lookup, settings.WorkerAPIOrigin,
	)

	if addresses := pickValue(false, "", workerAPIAddressesEnv, lookup, ""); addresses != "" {
		settings.WorkerAPIAddresses = strings.Split(addresses, ",")
	}

	if text := pickValue(false, "", workerAPIPortEnv, lookup, ""); text != "" {
		port, err := strconv.ParseUint(text, 10, 16)
		if err != nil {
			return fmt.Errorf("%s %q: %w", workerAPIPortEnv, text, errWorkerAPIPort)
		}

		settings.WorkerAPIPort = uint16(port)
	}

	err := checkServerForms(*settings)
	if err != nil {
		return fmt.Errorf("environment: %w", err)
	}

	return nil
}

// applyServerFlags puts the changed flags over settings.
func applyServerFlags(settings *serverSettings, flags *pflag.FlagSet) error {
	var domainErr, originErr, addressErr, portErr error

	if flags.Changed(trustDomainFlag) {
		settings.TrustDomain, domainErr = flags.GetString(trustDomainFlag)
	}

	if flags.Changed(workerAPIOriginFlag) {
		settings.WorkerAPIOrigin, originErr = flags.GetString(workerAPIOriginFlag)
	}

	if flags.Changed(workerAPIAddressFlag) {
		settings.WorkerAPIAddresses, addressErr = flags.GetStringArray(workerAPIAddressFlag)
	}

	if flags.Changed(workerAPIPortFlag) {
		settings.WorkerAPIPort, portErr = flags.GetUint16(workerAPIPortFlag)
	}

	err := errors.Join(domainErr, originErr, addressErr, portErr, checkServerForms(*settings))
	if err != nil {
		return fmt.Errorf("flags: %w", err)
	}

	return nil
}

// checkServerForms refuses a value of a wrong form as soon as its layer sets it, even if
// a later layer replaces it, and also without an origin.
func checkServerForms(settings serverSettings) error {
	config := identity.Config{TrustDomain: settings.TrustDomain}

	err := config.Validate()
	if err != nil {
		return fmt.Errorf("trust domain: %w", err)
	}

	if settings.WorkerAPIOrigin != "" && !isOrigin(settings.WorkerAPIOrigin) {
		return fmt.Errorf(
			"server.worker_api_origin %q: %w", settings.WorkerAPIOrigin, errWorkerAPIOrigin,
		)
	}

	for _, address := range settings.WorkerAPIAddresses {
		_, err := netip.ParseAddr(address)
		if err != nil {
			return fmt.Errorf(
				"server.worker_api_addresses %q: %w", address, errWorkerAPIAddress,
			)
		}
	}

	return nil
}

// isOrigin says whether raw is https, a host and perhaps a port, and nothing more.
func isOrigin(raw string) bool {
	origin, err := url.Parse(raw)
	if err != nil || origin.Hostname() == "" || raw != "https://"+origin.Host {
		return false
	}

	port := origin.Port()
	if port == "" {
		return !strings.HasSuffix(origin.Host, ":")
	}

	number, err := strconv.ParseUint(port, 10, 16)

	return err == nil && number > 0
}
