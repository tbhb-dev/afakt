// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"hash"
	"io"
	"net"
	"slices"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// Transfer opens the tunnel of a call's transfer, and has write send the bytes.
// Only if that works does it send the status, without which the host takes none
// of the bytes for whole. It returns the status once the host has ended the
// tunnel too, which it does after it has read all. write's context also ends when
// the host resets the tunnel.
func (s *Session) Transfer(
	ctx context.Context, tunnelID string, write func(context.Context, io.Writer) error,
) (guestv1.TransferStatus, error) {
	var status guestv1.TransferStatus

	err := s.upload(ctx, "/v1/transfers/"+tunnelID, tunnelID,
		func(ctx context.Context, send net.Conn) error {
			out := &counted{send, 0, sha256.New()}

			err := write(ctx, out)
			if err != nil {
				return err
			}

			status = guestv1.TransferStatus{
				Type:  guestv1.TransferStatusTypeEnd,
				Bytes: out.bytes, Sha256: hex.EncodeToString(out.sum.Sum(nil)),
			}

			data, err := json.Marshal(status)
			if err != nil {
				return fmt.Errorf("encode the status: %w", err)
			}

			return shared.WriteFrame(send, shared.Frame{Channel: shared.Status, Payload: data})
		})
	if err != nil {
		return status, fmt.Errorf("transfer: %w", err)
	}

	return status, nil
}

// counted sends what it gets in frames, and counts and hashes it.
type counted struct {
	to    io.Writer
	bytes int
	sum   hash.Hash
}

func (c *counted) Write(data []byte) (int, error) {
	sent := 0

	for part := range slices.Chunk(data, shared.MaxPayload) {
		err := shared.WriteFrame(c.to, shared.Frame{Channel: shared.Output, Payload: part})
		if err != nil {
			return sent, err
		}

		_, _ = c.sum.Write(part) // A hash never fails.
		c.bytes += len(part)
		sent += len(part)
	}

	return sent, nil
}
