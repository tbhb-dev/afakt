// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	// messagePage is how many messages one page of a walk has.
	messagePage = 256
	// walkIdle removes the consumer of a walk that a crash interrupted.
	walkIdle = time.Minute
)

var (
	errWalk = fmt.Errorf("%w: NATS delivered only part of the messages of %s",
		workloads.ErrContentStoreUnavailable, contentStream)
	errMetadata = fmt.Errorf("%w: a metadata message of %s doesn't parse",
		workloads.ErrContentDamaged, contentStream)
	errInvalidSubject = errors.New("expected one object subject")
)

// walkMetadata reads the metadata of the objects after a sequence.
func (o Objects) walkMetadata(
	ctx context.Context, after uint64, page func([]metadata),
) error {
	var cfg jetstream.ConsumerConfig

	cfg.FilterSubject = metaSubjects + ">"

	return o.walk(ctx, cfg, after, func(messages []delivered) error {
		found := make([]metadata, 0, len(messages))

		for _, message := range messages {
			var meta struct {
				Name    string `json:"name"`
				NUID    string `json:"nuid"`
				Deleted bool   `json:"deleted"`
			}

			// Which bytes such a message names stays unknown, so the walk
			// stops there and nothing gets removed for want of a name.
			if json.Unmarshal(message.data, &meta) != nil {
				return errMetadata
			}

			found = append(found, metadata{
				objectMessage: message.objectMessage,
				Name:          meta.Name,
				NUID:          meta.NUID,
				Deleted:       meta.Deleted,
			})
		}

		page(found)

		return nil
	})
}

// walkChunks reads where every chunk is, without its bytes.
func (o Objects) walkChunks(ctx context.Context, page func([]chunk)) error {
	var cfg jetstream.ConsumerConfig

	cfg.FilterSubject, cfg.HeadersOnly = chunkSubjects+">", true

	return o.walk(ctx, cfg, 0, func(messages []delivered) error {
		found := make([]chunk, 0, len(messages))

		for _, message := range messages {
			nuid := strings.TrimPrefix(message.subject, chunkSubjects)
			found = append(found, chunk{objectMessage: message.objectMessage, NUID: nuid})
		}

		page(found)

		return nil
	})
}

// delivered is one message of a walk.
type delivered struct {
	objectMessage

	subject string
	data    []byte
}

// walk reads the messages of the bucket's stream in pages, through a consumer of
// its own. It stops at the first page that fails.
func (o Objects) walk(
	ctx context.Context, cfg jetstream.ConsumerConfig, after uint64,
	page func([]delivered) error,
) error {
	store, err := o.open(ctx)
	if err != nil {
		return err
	}

	cfg.DeliverPolicy, cfg.OptStartSeq = jetstream.DeliverByStartSequencePolicy, after+1
	cfg.AckPolicy, cfg.InactiveThreshold = jetstream.AckNonePolicy, walkIdle
	cfg.MemoryStorage = true

	consumer, err := store.stream.CreateConsumer(ctx, cfg)
	if err != nil {
		return contentError("read "+contentStream, err)
	}

	// If this fails, the server removes the idle consumer by itself.
	defer func() { _ = store.stream.DeleteConsumer(ctx, consumer.CachedInfo().Name) }()

	for {
		messages, err := fetch(ctx, consumer)
		if err != nil {
			return contentError("read "+contentStream, err)
		}

		if len(messages) == 0 {
			break
		}

		err = page(messages)
		if err != nil {
			return err
		}
	}

	info, err := consumer.Info(ctx)
	if err != nil {
		return contentError("read "+contentStream, err)
	}

	if info.NumPending > 0 {
		return errWalk
	}

	return nil
}

func fetch(ctx context.Context, consumer jetstream.Consumer) ([]delivered, error) {
	batch, err := consumer.FetchNoWait(messagePage)
	if err != nil {
		return nil, errors.Join(err)
	}

	var messages []delivered

	for message := range batch.Messages() {
		meta, err := message.Metadata()
		if err != nil {
			return nil, errors.Join(err)
		}

		position := objectMessage{Sequence: meta.Sequence.Stream, At: meta.Timestamp}
		messages = append(messages, delivered{
			objectMessage: position,
			subject:       message.Subject(), data: message.Data(),
		})
	}

	return messages, errors.Join(batch.Error(), ctx.Err())
}

// newestChunk returns the newest chunk of a NUID.
func (o Objects) newestChunk(ctx context.Context, nuid string) (objectMessage, bool, error) {
	return o.newest(ctx, chunkSubjects+nuid)
}

// newestMetadata returns the newest metadata message of a name.
func (o Objects) newestMetadata(
	ctx context.Context, name string,
) (objectMessage, bool, error) {
	return o.newest(ctx, metaSubject(name))
}

func (o Objects) newest(ctx context.Context, subject string) (objectMessage, bool, error) {
	var none objectMessage

	store, err := o.open(ctx)
	if err != nil {
		return none, false, err
	}

	message, err := store.stream.GetLastMsgForSubject(ctx, subject)
	if errors.Is(err, jetstream.ErrMsgNotFound) {
		return none, false, nil
	}

	if err != nil {
		return none, false, contentError("read "+contentStream, err)
	}

	return objectMessage{Sequence: message.Sequence, At: message.Time}, true, nil
}

// purgeChunks removes the chunks of one NUID up to a sequence.
func (o Objects) purgeChunks(ctx context.Context, nuid string, through uint64) error {
	return o.purge(ctx, chunkSubjects+nuid, through)
}

// purgeMetadata removes the metadata of one name up to a sequence.
func (o Objects) purgeMetadata(ctx context.Context, name string, through uint64) error {
	return o.purge(ctx, metaSubject(name), through)
}

// oneSubject refuses a subject that would take more than one object with it: a
// NUID and an encoded name have no wildcard.
func oneSubject(subject string) error {
	if strings.ContainsAny(subject, "*> ") || strings.HasSuffix(subject, ".") {
		return contentError("remove from "+contentStream, errInvalidSubject)
	}

	return nil
}

func (o Objects) purge(ctx context.Context, subject string, through uint64) error {
	err := oneSubject(subject)
	if err != nil {
		return err
	}

	store, err := o.open(ctx)
	if err != nil {
		return err
	}

	err = store.stream.Purge(ctx, jetstream.WithPurgeSubject(subject),
		jetstream.WithPurgeSequence(through+1))
	if err != nil {
		return contentError("remove from "+contentStream, err)
	}

	return nil
}
