// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"strconv"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
)

var (
	errProgramPort = errors.New("the guest reported a port outside the TCP range")
	errNotTCP      = errors.New("the site connection is not TCP")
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

	if next.Port < 1 || next.Port > math.MaxUint16 {
		return connections.Program{}, errProgramPort
	}

	return connections.Program{
		Name: next.Name, Port: uint16(next.Port),
		Open: func(ctx context.Context) (connections.Stream, error) {
			stream, err := p.open(ctx, next.Id)
			if err != nil {
				return nil, err
			}

			return stream, nil
		},
		Refuse: func(ctx context.Context) {
			// The router calls Refuse for both admission failures and failed opens,
			// including ErrBusy from either direction.
			_, _ = p.session.CloseConnectionWithResponse(ctx, next.Id)
		},
	}, nil
}

func (p guestPrograms) open(ctx context.Context, connID string) (programStream, error) {
	output, err := p.session.ConnectionOutput(ctx, connID)
	if err != nil {
		return programStream{}, err
	}

	input, err := p.session.ConnectionInput(ctx, connID)
	if err != nil {
		_ = output.Close()

		return programStream{}, err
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

//nolint:forbidigo // Guest connection errors return on the guest protocol.
type publicDialer struct{ net.Dialer }

//nolint:ireturn // The connections router requires its connection interface.
func (d publicDialer) Dial(
	ctx context.Context,
	name string,
	port uint16,
) (connections.Conn, error) {
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(name, strconv.Itoa(int(port))))
	if err != nil {
		return nil, fmt.Errorf("connect to the site: %w", err)
	}

	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		_ = conn.Close()

		return nil, errNotTCP
	}

	return tcp, nil
}
