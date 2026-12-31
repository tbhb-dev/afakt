// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

package proxysandbox

import (
	"errors"
	"fmt"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

var (
	errLocalNameServers = errors.New("the only name servers of this Mac are on the Mac itself, " +
		"which the workload proxy's sandbox can't reach")
	errLinkPath = errors.New("the path of the server's socket has a control character")
)

// rules denies everything but signals to itself, facts about its own process, and TCP and UDP to every address but
// loopback, so also to the Mac's other addresses.
// Keep them as they are: a later deny of loopback does nothing after (allow network-outbound (remote ip)).
const rules = `(version 1)
(deny default)
(deny process-info*)
(allow process-info* (target self))
(deny sysctl-read)
(allow signal (target self))
(allow network-outbound
  (require-all (remote tcp) (socket-protocol IPPROTO_TCP))
  (require-all (remote udp) (socket-protocol IPPROTO_UDP)))
(deny network-outbound (remote ip "localhost:*"))
`

// profile returns the sandbox's profile. A link that isn't empty is the server's socket, which gets one more rule
// for that one path, as the system resolves it.
func profile(link string) (string, error) {
	if link == "" {
		return rules, nil
	}

	folder, err := filepath.EvalSymlinks(filepath.Dir(link))
	if err != nil {
		return "", fmt.Errorf("find the folder of the server's socket: %w", err)
	}

	path := filepath.Join(folder, filepath.Base(link))
	if strings.ContainsFunc(path, unicode.IsControl) {
		return "", errLinkPath
	}

	quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(path)

	return rules + `(allow network-outbound (remote unix-socket (path-literal "` + quoted + `")))` + "\n", nil
}

// Reachable returns the listed name servers that the proxy asks: those that aren't on this Mac, of which the sandbox
// refuses the ones on loopback. own holds the Mac's addresses, each with its network. It fails if servers are listed and all of them are on the Mac.
func Reachable(listed []netip.Addr, own []netip.Prefix) ([]netip.Addr, error) {
	kept := slices.DeleteFunc(slices.Clone(listed), func(server netip.Addr) bool {
		server = server.Unmap()

		return server.IsLoopback() || server.IsUnspecified() ||
			slices.ContainsFunc(
				own,
				func(network netip.Prefix) bool { return network.Addr().Unmap() == server },
			)
	})

	if len(listed) != 0 && len(kept) == 0 {
		return nil, errLocalNameServers
	}

	return kept, nil
}
