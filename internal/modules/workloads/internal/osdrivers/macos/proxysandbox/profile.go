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

var errLinkPath = errors.New("the path of the server's socket has a control character")

// rules denies everything but signals to itself, facts about its own process, and TCP and UDP to every address but
// this Mac's: "localhost" is loopback and the Mac's other addresses.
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

// portRule allows one port of this Mac, over TCP and UDP. It comes after the deny of them all, which it narrows.
const portRule = `(allow network-outbound
  (require-all (remote tcp "localhost:%[1]d") (socket-protocol IPPROTO_TCP))
  (require-all (remote udp "localhost:%[1]d") (socket-protocol IPPROTO_UDP)))
`

// profile returns the sandbox's profile. A link that isn't empty is the server's socket, which gets one more rule
// for that one path, as [Resolve] has it. A name server on this Mac gets a rule for its port. own holds the Mac's
// addresses, each with its network.
//
// A profile can't name one address, so the rule of a port allows it at each address of the Mac.
func profile(link string, nameServers []netip.AddrPort, own []netip.Prefix) (string, error) {
	var (
		made    strings.Builder
		allowed []uint16
	)

	made.WriteString(rules)

	for _, server := range nameServers {
		if onThisMac(server.Addr(), own) && !slices.Contains(allowed, server.Port()) {
			allowed = append(allowed, server.Port())
			fmt.Fprintf(&made, portRule, server.Port())
		}
	}

	if link == "" {
		return made.String(), nil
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

	made.WriteString(
		`(allow network-outbound (remote unix-socket (path-literal "` + quoted + `")))` + "\n",
	)

	return made.String(), nil
}

// onThisMac says that a connection to address stays on this Mac.
func onThisMac(address netip.Addr, own []netip.Prefix) bool {
	address = address.Unmap()

	return address.IsLoopback() || address.IsUnspecified() || slices.ContainsFunc(
		own,
		func(network netip.Prefix) bool { return network.Addr().Unmap() == address },
	)
}

// Resolve returns the path that the process dials for the server's socket, without a link in its folders: the
// sandbox refuses to follow one, such as /tmp. A folder that can't be read leaves link as it is, and [Apply] then
// fails with the reason.
func Resolve(link string) string {
	folder, err := filepath.EvalSymlinks(filepath.Dir(link))
	if link == "" || err != nil {
		return link
	}

	return filepath.Join(folder, filepath.Base(link))
}
