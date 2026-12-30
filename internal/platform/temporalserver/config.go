// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"net"
	"strconv"

	"go.temporal.io/server/common/cluster"
	"go.temporal.io/server/common/config"
	"go.temporal.io/server/common/membership/static"
	"go.temporal.io/server/common/primitives"
	"go.temporal.io/server/temporal"

	sqliteplugin "go.temporal.io/server/common/persistence/sql/sqlplugin/sqlite"
)

const (
	loopback    = "127.0.0.1"
	clusterName = "active"
	disabled    = "disabled" // Archival, as Temporal writes it.

	// Only clusters that replicate use it, but Temporal wants one.
	failoverStep = 10
)

// serverConfig runs all services of Temporal on loopback, one on each port in the order
// of [temporal.DefaultServices]. It has no port for pprof or metrics.
func serverConfig(
	database config.SQL, ports []int,
) (*config.Config, map[primitives.ServiceName]static.Hosts) {
	var cfg config.Config

	hosts := make(map[primitives.ServiceName]static.Hosts)
	cfg.Services = map[string]config.Service{}

	for i, name := range temporal.DefaultServices {
		var service config.Service

		service.RPC.GRPCPort, service.RPC.BindOnIP = ports[i], loopback
		cfg.Services[name] = service
		address := net.JoinHostPort(loopback, strconv.Itoa(ports[i]))
		hosts[primitives.ServiceName(name)] = static.SingleLocalHost(address)
	}

	frontend := hosts[primitives.FrontendService].Self

	cfg.Persistence.DefaultStore = sqliteplugin.PluginName
	cfg.Persistence.VisibilityStore = sqliteplugin.PluginName
	cfg.Persistence.NumHistoryShards = 1

	var store config.DataStore

	store.SQL = &database
	cfg.Persistence.DataStores = map[string]config.DataStore{sqliteplugin.PluginName: store}

	var info cluster.ClusterInformation

	info.Enabled, info.InitialFailoverVersion, info.RPCAddress = true, 1, frontend
	cfg.ClusterMetadata = &cluster.Config{
		EnableGlobalNamespace: false, FailoverVersionIncrement: failoverStep,
		MasterClusterName: clusterName, CurrentClusterName: clusterName,
		ClusterInformation: map[string]cluster.ClusterInformation{
			clusterName: info,
		},
		Tags: nil,
	}
	cfg.DCRedirectionPolicy.Policy = "noop"
	cfg.PublicClient.HostPort = frontend
	cfg.Archival.History.State, cfg.Archival.Visibility.State = disabled, disabled
	cfg.NamespaceDefaults.Archival.History.State = disabled
	cfg.NamespaceDefaults.Archival.Visibility.State = disabled

	return &cfg, hosts
}
