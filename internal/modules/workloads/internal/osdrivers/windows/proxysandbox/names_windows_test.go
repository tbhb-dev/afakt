// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxysandbox_test

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/windows/proxysandbox"
)

const (
	questionID = 0x4afa
	dnsHeader  = 12
	// adapterList is more than the list of a computer's network adapters takes.
	adapterList = 256 << 10
)

// question is a DNS message that asks for the name servers of the root, which every resolver knows.
func question() []byte {
	message := binary.BigEndian.AppendUint16(nil, questionID)

	// Recursion desired, one question: the root's name, type NS, class IN.
	return append(message, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 2, 0, 1)
}

// asksAndHears says whether the name server at address answers over network.
func asksAndHears(network, address string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), refused)
	defer cancel()

	conn, err := new(net.Dialer).DialContext(ctx, network, address)
	if err != nil {
		return false
	}

	defer func() { _ = conn.Close() }()

	deadline, _ := ctx.Deadline()
	sent := question()

	if network == "tcp" {
		sent = append(binary.BigEndian.AppendUint16(nil, uint16(len(sent))), sent...)
	}

	err = conn.SetDeadline(deadline)
	if err == nil {
		_, err = conn.Write(sent)
	}

	if err != nil {
		return false
	}

	// A TCP message comes after its length.
	before := 0
	if network == "tcp" {
		before = 2
	}

	got := make([]byte, 4096)

	length, err := io.ReadAtLeast(conn, got, before+dnsHeader)

	return err == nil && length >= before+dnsHeader &&
		binary.BigEndian.Uint16(got[before:]) == questionID
}

// answeredBy asks each server over UDP and TCP, and returns what answered.
func answeredBy(servers []string) []string {
	var answered []string

	for _, server := range servers {
		for _, network := range []string{"udp", "tcp"} {
			if asksAndHears(network, server) {
				answered = append(answered, network+" "+server)
			}
		}
	}

	return answered
}

// nameServers are the computer's name servers on port 53, apart from the ones on itself, which the sandbox refuses,
// and the placeholders that Windows lists for an adapter without one.
func nameServers(t *testing.T) []string {
	t.Helper()

	buffer := make([]byte, adapterList)
	length := uint32(len(buffer))
	first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
	check(t, windows.GetAdaptersAddresses(
		windows.AF_UNSPEC,
		windows.GAA_FLAG_SKIP_ANYCAST|windows.GAA_FLAG_SKIP_MULTICAST,
		0,
		first,
		&length,
	))

	own := map[netip.Addr]bool{}
	placeholders := netip.MustParsePrefix("fec0::/10")

	var listed []netip.Addr

	for adapter := first; adapter != nil; adapter = adapter.Next {
		for unicast := adapter.FirstUnicastAddress; unicast != nil; unicast = unicast.Next {
			address, _ := netip.AddrFromSlice(unicast.Address.IP())
			own[address.Unmap()] = true
		}

		if adapter.OperStatus != windows.IfOperStatusUp {
			continue
		}

		for server := adapter.FirstDnsServerAddress; server != nil; server = server.Next {
			address, ok := netip.AddrFromSlice(server.Address.IP())
			if ok {
				listed = append(listed, address.Unmap())
			}
		}
	}

	var servers []string

	for _, address := range listed {
		at := netip.AddrPortFrom(address, 53).String()
		if !own[address] && !address.IsLoopback() && !placeholders.Contains(address) &&
			!slices.Contains(servers, at) {
			servers = append(servers, at)
		}
	}

	return servers
}

// The sandboxed program reaches each of the computer's name servers that the computer reaches, over UDP and TCP.
func TestSandboxReachesTheNameServers(t *testing.T) {
	t.Parallel()

	servers := nameServers(t)
	outside := answeredBy(servers)

	if len(outside) == 0 {
		t.Skip("no name server of this computer's on another one answers:", servers)
	}

	exe := program(t)

	sandbox, err := proxysandbox.New(name("names"), exe)
	if err != nil || sandbox == nil {
		t.Fatal(err)

		return
	}

	var what tries

	what.NameServers = servers
	inside := started(t, sandbox, what).Answered
	check(t, sandbox.Delete())

	for _, question := range outside {
		if !slices.Contains(inside, question) {
			t.Errorf("no answer in the sandbox to %s", question)
		}
	}

	t.Logf("in the sandbox, these answered: %q", inside)
}
