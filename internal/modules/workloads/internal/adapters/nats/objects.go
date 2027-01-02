// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/nats-io/nats.go/jetstream"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	busnats "go.tbhb.dev/afakt/internal/platform/events/nats"
)

// The bucket's stream and its subjects. The chunks of an object are on the
// subject of its NUID, and its metadata on the subject of its encoded name.
const (
	contentStream = "OBJ_" + contentBucket
	chunkSubjects = "$O." + contentBucket + ".C."
	metaSubjects  = "$O." + contentBucket + ".M."
	// JetStream answers a publish that found no room with its code for a failed
	// write, and this text.
	storeFailed jetstream.ErrorCode = 10077
	noRoom                          = "maximum bytes exceeded"
)

// Objects is the workload content in the object store. It opens the bucket for
// each call, so that a bucket that comes back works without a restart.
type Objects struct{ bus busnats.Bus }

var (
	_ app.ContentStore = (*Objects)(nil)
	_ error            = (*jetstream.APIError)(nil) // errortype: NATS returns it as a pointer.
)

// contentError keeps what a remote server says out of the text and says whether
// the bucket is full.
func contentError(action string, err error) error {
	cause := workloads.ErrContentStoreUnavailable

	if isStoreFull(err) {
		cause = workloads.ErrContentStoreFull
	}

	return fmt.Errorf("%w: %w", cause, busnats.StreamError(action, err))
}

func isStoreFull(err error) bool {
	refused, ok := errors.AsType[*jetstream.APIError](err)

	return ok && refused.ErrorCode == storeFailed && strings.Contains(refused.Description, noRoom)
}

// Put stores data as a new object, and returns its NUID.
func (o Objects) Put(ctx context.Context, name string, data []byte) (string, error) {
	store, err := o.open(ctx)
	if err != nil {
		return "", err
	}

	var meta jetstream.ObjectMeta

	meta.Name = name

	info, err := store.Put(ctx, meta, bytes.NewReader(data))
	if err != nil {
		return "", contentError("write "+contentBucket, err)
	}

	return info.NUID, nil
}

// Get reads the chunks of an object from the stream, at most limit bytes and one
// chunk more. Unlike a read through the bucket, it doesn't wait for chunks that
// are gone. The caller checks the bytes.
func (o Objects) Get(ctx context.Context, name, nuid string, limit int64) ([]byte, error) {
	store, err := o.open(ctx)
	if err != nil {
		return nil, err
	}

	info, err := store.GetInfo(ctx, name)
	if errors.Is(err, jetstream.ErrObjectNotFound) || err == nil && info.NUID != nuid {
		return nil, workloads.ErrContentDamaged
	}

	if err != nil {
		return nil, contentError("read "+contentBucket, err)
	}

	var (
		data     []byte
		sequence uint64 = 1
	)

	for int64(len(data)) <= limit {
		message, err := store.stream.GetMsg(ctx, sequence,
			jetstream.WithGetMsgSubject(chunkSubjects+nuid))
		if errors.Is(err, jetstream.ErrMsgNotFound) {
			break
		}

		if err != nil {
			return nil, contentError("read "+contentStream, err)
		}

		data = append(data, message.Data...)
		sequence = message.Sequence + 1
	}

	return data, nil
}

// Remove removes the chunks and the metadata of one object through the stream.
// It never writes a delete marker, so it also works in a full bucket. If the
// name has other bytes than the record says, it removes nothing.
func (o Objects) Remove(ctx context.Context, name, nuid string) error {
	store, err := o.open(ctx)
	if err != nil {
		return err
	}

	info, err := store.GetInfo(ctx, name, jetstream.GetObjectInfoShowDeleted())
	switch {
	case errors.Is(err, jetstream.ErrObjectNotFound):
	case err != nil:
		return contentError("read "+contentBucket, err)
	case nuid != "" && info.NUID != nuid:
		return fmt.Errorf("%w: the object has other bytes than its record, so it stays",
			workloads.ErrContentDamaged)
	default:
		nuid = info.NUID
	}

	subjects := []string{metaSubject(name)}
	if nuid != "" {
		// The chunks go first, so that a repetition still finds them.
		subjects = []string{chunkSubjects + nuid, metaSubject(name)}
	}

	return store.purgeAll(ctx, subjects...)
}

// purgeAll removes every message of each subject, in order. It refuses a
// subject that would take more than one object with it.
func (b *bucket) purgeAll(ctx context.Context, subjects ...string) error {
	for _, subject := range subjects {
		err := oneSubject(subject)
		if err != nil {
			return err
		}

		err = b.stream.Purge(ctx, jetstream.WithPurgeSubject(subject))
		if err != nil {
			return contentError("remove from "+contentStream, err)
		}
	}

	return nil
}

// bucket is the object store with the stream below it.
type bucket struct {
	jetstream.ObjectStore

	stream jetstream.Stream
}

func (o Objects) open(ctx context.Context) (*bucket, error) {
	client, err := o.bus.JetStream()
	if err != nil {
		return nil, contentError("use JetStream", err)
	}

	store, err := client.ObjectStore(ctx, contentBucket)
	if err != nil {
		return nil, contentError("open "+contentBucket, err)
	}

	stream, err := client.Stream(ctx, contentStream)
	if err != nil {
		return nil, contentError("read "+contentStream, err)
	}

	return &bucket{ObjectStore: store, stream: stream}, nil
}

func metaSubject(name string) string {
	return metaSubjects + base64.URLEncoding.EncodeToString([]byte(name))
}
