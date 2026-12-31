// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

// Command console is a Mac's afakt-workload that also keeps the guest's console,
// for the tests of a guest that panics in images/vm-base/supervisor-test.sh. It
// writes the console to console.log in the workload's folder, with the time
// before each line, and logs when the VM starts and ends.
package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/netip"
	"os"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/hypervisor"
	"go.tbhb.dev/afakt/internal/driver/macos/vz"
)

func main() {
	log.SetFlags(log.Ltime | log.Lmicroseconds)

	err := serve()
	if err != nil {
		log.Print(err)
	}

	os.Exit(vmprovider.Status(err))
}

func serve() error {
	// The supervisor runs in the workload's folder.
	file, err := os.OpenFile("console.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = file.Close() }()

	// A guest that panics connects to nothing.
	connect := vmprovider.Connect{Local: func(*supervisor.Config, ...netip.AddrPort) {}, Model: nil}

	return vmprovider.Serve(connect, func(string) hypervisor.Driver {
		return logged{vz.Driver{Console: &stamped{out: file, middle: false}}}
	})
}

// stamped writes the time before each line.
type stamped struct {
	out    io.Writer
	middle bool // The last write ended within a line.
}

// Write never fails, as the console's writer mustn't.
func (s *stamped) Write(data []byte) (int, error) {
	for _, part := range bytes.SplitAfter(data, []byte("\n")) {
		if len(part) == 0 {
			continue
		}

		if !s.middle {
			_, _ = io.WriteString(s.out, time.Now().Format("15:04:05.000 "))
		}

		_, _ = s.out.Write(part)
		s.middle = part[len(part)-1] != '\n'
	}

	return len(data), nil
}

// logged says in the supervisor's log when the VM starts and ends.
type logged struct{ vz.Driver }

//nolint:ireturn // Start has to match hypervisor.Driver.
func (l logged) Start(ctx context.Context, spec workload.Machine) (hypervisor.VM, error) {
	log.Print("starting the VM")

	machine, err := l.Driver.Start(ctx, spec)
	if err != nil {
		return nil, errors.Join(err)
	}

	log.Print("the VM started")

	return loggedVM{machine}, nil
}

type loggedVM struct{ hypervisor.VM }

func (l loggedVM) Destroy(ctx context.Context) error {
	log.Print("ending the VM's process")

	err := l.VM.Destroy(ctx)

	log.Print("the VM has ended: ", err)

	return errors.Join(err)
}
