// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
)

type guestPrograms struct {
	session *guestclient.Session
	reports *guestclient.Reports
}

func (p guestPrograms) Next(_ context.Context) (connections.Program, error) {
	next, err := p.reports.Next()
	if err != nil {
		return connections.Program{}, fmt.Errorf("read a program connection: %w", err)
	}

	return connections.Program{
		Name: next.Name, Port: uint16(next.Port), // The guest client checks the port range.
		Open: func(ctx context.Context) (connections.Stream, error) {
			return p.open(ctx, next.Id)
		},
		Refuse: func(ctx context.Context) {
			// The router calls Refuse for both admission failures and failed opens,
			// including ErrBusy from either direction.
			_, _ = p.session.CloseConnectionWithResponse(ctx, next.Id)
		},
	}, nil
}

func (p guestPrograms) open(ctx context.Context, id string) (connections.Stream, error) {
	output, err := p.session.ConnectionOutput(ctx, id)
	if err != nil {
		return nil, err
	}

	input, err := p.session.ConnectionInput(ctx, id)
	if err != nil {
		_ = output.Close()

		return nil, err
	}

	return programStream{ReadCloser: output, Upload: input}, nil
}

type programStream struct {
	io.ReadCloser
	*guestclient.Upload
}

func (s programStream) Close() error {
	return errors.Join(s.ReadCloser.Close(), s.Upload.Close())
}

type publicDialer struct{ net.Dialer }

func (d publicDialer) Dial(
	ctx context.Context,
	name string,
	port uint16,
) (connections.Conn, error) {
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(name, strconv.Itoa(int(port))))
	if err != nil {
		return nil, fmt.Errorf("connect to the site: %w", err)
	}

	// The TCP network above always gives a TCP connection.
	return conn.(*net.TCPConn), nil
}
