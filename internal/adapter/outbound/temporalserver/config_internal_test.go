// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"testing"

	"go.temporal.io/server/common/config"
)

// A web page can reach loopback, so Temporal has no port for pprof or metrics, and no
// port beyond loopback (tbhb-dev/afakt#1391).
func TestServerConfigPorts(t *testing.T) {
	t.Parallel()

	var database config.SQL

	cfg, _ := serverConfig(database, []int{1, 2, 3, 4})

	if cfg.Global.PProf.Port != 0 || cfg.Global.Metrics != nil {
		t.Errorf("pprof on %d, metrics %v", cfg.Global.PProf.Port, cfg.Global.Metrics)
	}

	for name, service := range cfg.Services {
		rpc := service.RPC
		if rpc.BindOnIP != "127.0.0.1" || rpc.HTTPPort != 0 || rpc.MembershipPort != 0 {
			t.Errorf("%s listens as %+v", name, rpc)
		}
	}
}
