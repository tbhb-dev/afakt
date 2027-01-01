// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The settings of the table [server]: the trust domain, the listeners of the worker API
// and the workload API, and the listener of the af API.

package main

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
)

const (
	trustDomainFlag        = "trust-domain"
	workerAPIOriginFlag    = "worker-api-origin"
	workerAPIAddressFlag   = "worker-api-address"
	workerAPIPortFlag      = "worker-api-port"
	workloadAPIOriginFlag  = "workload-api-origin"
	workloadAPIAddressFlag = "workload-api-address"
	workloadAPIPortFlag    = "workload-api-port"
	afAPIOriginFlag        = "af-api-origin"
	afAPIAddressFlag       = "af-api-address"
	afAPIPortFlag          = "af-api-port"

	trustDomainEnv          = "AFAKT_NEXT_SERVER_TRUST_DOMAIN"
	workerAPIOriginEnv      = "AFAKT_NEXT_SERVER_WORKER_API_ORIGIN"
	workerAPIAddressesEnv   = "AFAKT_NEXT_SERVER_WORKER_API_ADDRESSES"
	workerAPIPortEnv        = "AFAKT_NEXT_SERVER_WORKER_API_PORT"
	workloadAPIOriginEnv    = "AFAKT_NEXT_SERVER_WORKLOAD_API_ORIGIN"
	workloadAPIAddressesEnv = "AFAKT_NEXT_SERVER_WORKLOAD_API_ADDRESSES"
	workloadAPIPortEnv      = "AFAKT_NEXT_SERVER_WORKLOAD_API_PORT"
	afAPIOriginEnv          = "AFAKT_NEXT_SERVER_AF_API_ORIGIN"
	afAPIAddressesEnv       = "AFAKT_NEXT_SERVER_AF_API_ADDRESSES"
	afAPIPortEnv            = "AFAKT_NEXT_SERVER_AF_API_PORT"

	defaultWorkerAPIPort   = 9440
	defaultWorkloadAPIPort = 9441
	defaultAFAPIPort       = 9442
)

var (
	errAPIOrigin = errors.New(
		"must be https, a host, and perhaps a port, and nothing else",
	)
	errAPIAddress   = errors.New("must be an IP address")
	errNoAPIAddress = errors.New("is empty, so the API would listen nowhere")
	errAPIPort      = errors.New("must be a port in 0..65535")
	errOneOrigin    = errors.New(
		"is missing: set both server.worker_api_origin and server.workload_api_origin, " +
			"or neither",
	)
)

// serverSettings is the table [server].
type serverSettings struct {
	// TrustDomain is the name in each identity. Empty means that the server makes one.
	TrustDomain string `toml:"trust_domain"`
	// WorkerAPIOrigin is the address that workers use, and WorkloadAPIOrigin the
	// one that supervisors and proxies use. Set both or neither.
	WorkerAPIOrigin      string   `toml:"worker_api_origin"`
	WorkerAPIAddresses   []string `toml:"worker_api_addresses"`
	WorkerAPIPort        uint16   `toml:"worker_api_port"`
	WorkloadAPIOrigin    string   `toml:"workload_api_origin"`
	WorkloadAPIAddresses []string `toml:"workload_api_addresses"`
	WorkloadAPIPort      uint16   `toml:"workload_api_port"`
	// AFAPIOrigin enables the listener and the creation of sign-in tokens.
	AFAPIOrigin    string   `toml:"af_api_origin"`
	AFAPIAddresses []string `toml:"af_api_addresses"`
	AFAPIPort      uint16   `toml:"af_api_port"`
}

func defaultServerSettings() serverSettings {
	return serverSettings{
		TrustDomain:          identity.DefaultConfig().TrustDomain,
		WorkerAPIOrigin:      "",
		WorkerAPIAddresses:   bothLoopbacks(),
		WorkerAPIPort:        defaultWorkerAPIPort,
		WorkloadAPIOrigin:    "",
		WorkloadAPIAddresses: bothLoopbacks(),
		WorkloadAPIPort:      defaultWorkloadAPIPort,
		AFAPIOrigin:          "",
		AFAPIAddresses:       bothLoopbacks(),
		AFAPIPort:            defaultAFAPIPort,
	}
}

// bothLoopbacks are the addresses that an API with a proof of its own listens on by
// default.
func bothLoopbacks() []string { return []string{"127.0.0.1", "::1"} }

// apiSettings are the three settings of the listener of one API, with their names.
type apiSettings struct {
	key                                  string // Such as server.worker_api.
	originFlag, addressFlag, portFlag    string
	originEnv, addressesEnv, portEnvName string
	origin                               *string
	addresses                            *[]string
	port                                 *uint16
}

// apis returns the settings of each listener with a proof of its own, so that each
// gets the same checks.
func (s *serverSettings) apis() []apiSettings {
	return []apiSettings{
		{
			key: "server.worker_api", originFlag: workerAPIOriginFlag,
			addressFlag: workerAPIAddressFlag, portFlag: workerAPIPortFlag,
			originEnv: workerAPIOriginEnv, addressesEnv: workerAPIAddressesEnv,
			portEnvName: workerAPIPortEnv, origin: &s.WorkerAPIOrigin,
			addresses: &s.WorkerAPIAddresses, port: &s.WorkerAPIPort,
		},
		{
			key: "server.workload_api", originFlag: workloadAPIOriginFlag,
			addressFlag: workloadAPIAddressFlag, portFlag: workloadAPIPortFlag,
			originEnv: workloadAPIOriginEnv, addressesEnv: workloadAPIAddressesEnv,
			portEnvName: workloadAPIPortEnv, origin: &s.WorkloadAPIOrigin,
			addresses: &s.WorkloadAPIAddresses, port: &s.WorkloadAPIPort,
		},
		{
			key: "server.af_api", originFlag: afAPIOriginFlag,
			addressFlag: afAPIAddressFlag, portFlag: afAPIPortFlag,
			originEnv: afAPIOriginEnv, addressesEnv: afAPIAddressesEnv,
			portEnvName: afAPIPortEnv, origin: &s.AFAPIOrigin,
			addresses: &s.AFAPIAddresses, port: &s.AFAPIPort,
		},
	}
}

// listenAt returns the host:port pairs of an API's listener.
func listenAt(addresses []string, port uint16) []string {
	pairs := make([]string, 0, len(addresses))
	for _, address := range addresses {
		pairs = append(pairs, net.JoinHostPort(address, strconv.Itoa(int(port))))
	}

	return pairs
}

func addServerFlags(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.String(
		trustDomainFlag, "",
		"Name in each identity, instead of one that the server makes ("+trustDomainEnv+")",
	)
	addAPIFlags(flags, "worker API", "workers use it", defaultWorkerAPIPort,
		workerAPIOriginFlag, workerAPIAddressFlag, workerAPIPortFlag,
		workerAPIOriginEnv, workerAPIAddressesEnv, workerAPIPortEnv)
	addAPIFlags(flags, "workload API", "supervisors use it", defaultWorkloadAPIPort,
		workloadAPIOriginFlag, workloadAPIAddressFlag, workloadAPIPortFlag,
		workloadAPIOriginEnv, workloadAPIAddressesEnv, workloadAPIPortEnv)
	addAPIFlags(flags, "af API", "af uses it", defaultAFAPIPort,
		afAPIOriginFlag, afAPIAddressFlag, afAPIPortFlag,
		afAPIOriginEnv, afAPIAddressesEnv, afAPIPortEnv)
}

func addAPIFlags(
	flags *pflag.FlagSet, api, users string, port uint16,
	originFlag, addressFlag, portFlag, originEnv, addressesEnv, portEnv string,
) {
	flags.String(
		originFlag, "",
		"Address of the "+api+" as "+users+", without which there's none ("+originEnv+")",
	)
	flags.StringArray(
		addressFlag, nil,
		"IP address of the "+api+"'s listener, once for each, instead of 127.0.0.1 and ::1 ("+
			addressesEnv+")",
	)
	flags.Uint16(portFlag, port, "Port of the "+api+" ("+portEnv+")")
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

	err = checkListeners(settings)
	if err != nil {
		return none, err
	}

	return settings, nil
}

// checkListeners checks what only the final values can say: an API with an origin
// listens somewhere, and the two origins come together, because a worker without a
// workload API could join and never run anything.
func checkListeners(settings serverSettings) error {
	for _, api := range settings.apis() {
		if *api.origin != "" && len(*api.addresses) == 0 {
			return fmt.Errorf("%s_addresses %w", api.key, errNoAPIAddress)
		}
	}

	switch {
	case settings.WorkerAPIOrigin != "" && settings.WorkloadAPIOrigin == "":
		return fmt.Errorf("server.workload_api_origin %w", errOneOrigin)
	case settings.WorkerAPIOrigin == "" && settings.WorkloadAPIOrigin != "":
		return fmt.Errorf("server.worker_api_origin %w", errOneOrigin)
	default:
		return nil
	}
}

// applyServerEnv puts the variables that are set over settings. An empty one counts as
// unset.
func applyServerEnv(settings *serverSettings, lookup func(string) (string, bool)) error {
	settings.TrustDomain = pickValue(false, "", trustDomainEnv, lookup, settings.TrustDomain)

	for _, api := range settings.apis() {
		*api.origin = pickValue(false, "", api.originEnv, lookup, *api.origin)

		if addresses := pickValue(false, "", api.addressesEnv, lookup, ""); addresses != "" {
			*api.addresses = strings.Split(addresses, ",")
		}

		if text := pickValue(false, "", api.portEnvName, lookup, ""); text != "" {
			port, err := strconv.ParseUint(text, 10, 16)
			if err != nil {
				return fmt.Errorf("%s %q: %w", api.portEnvName, text, errAPIPort)
			}

			*api.port = uint16(port)
		}
	}

	err := checkServerForms(*settings)
	if err != nil {
		return fmt.Errorf("environment: %w", err)
	}

	return nil
}

// applyServerFlags puts the changed flags over settings.
func applyServerFlags(settings *serverSettings, flags *pflag.FlagSet) error {
	var failed []error

	if flags.Changed(trustDomainFlag) {
		var err error

		settings.TrustDomain, err = flags.GetString(trustDomainFlag)
		failed = append(failed, err)
	}

	for _, api := range settings.apis() {
		var originErr, addressErr, portErr error

		if flags.Changed(api.originFlag) {
			*api.origin, originErr = flags.GetString(api.originFlag)
		}

		if flags.Changed(api.addressFlag) {
			*api.addresses, addressErr = flags.GetStringArray(api.addressFlag)
		}

		if flags.Changed(api.portFlag) {
			*api.port, portErr = flags.GetUint16(api.portFlag)
		}

		failed = append(failed, originErr, addressErr, portErr)
	}

	err := errors.Join(append(failed, checkServerForms(*settings))...)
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

	for _, api := range settings.apis() {
		err = checkOrigin(api.key, *api.origin)
		if err != nil {
			return err
		}

		for _, address := range *api.addresses {
			_, err := netip.ParseAddr(address)
			if err != nil {
				return fmt.Errorf("%s_addresses %q: %w", api.key, address, errAPIAddress)
			}
		}
	}

	return nil
}

// checkOrigin refuses an origin of the API with this key that has more than an origin
// has. An empty one is unset.
func checkOrigin(key, origin string) error {
	if origin != "" && !isOrigin(origin) {
		return fmt.Errorf("%s_origin %q: %w", key, origin, errAPIOrigin)
	}

	return nil
}

// isOrigin says whether raw is https, a host and perhaps a port, and nothing more.
func isOrigin(raw string) bool {
	if !joinstring.ValidAddress(raw) {
		return false
	}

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
