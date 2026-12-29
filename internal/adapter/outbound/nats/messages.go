// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package nats

import (
	"context"
	"encoding/json/v2"
	"errors"
	"strings"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"go.tbhb.dev/afakt/internal/app/workload/content"
)

const (
	// messagePage is how many messages one page of a walk has.
	messagePage = 256
	// walkIdle removes the consumer of a walk that a crash interrupted.
	walkIdle = time.Minute
)

var (
	errWalk     = errors.New("NATS delivered only part of the messages of " + contentStream)
	errMetadata = errors.New("a metadata message of " + contentStream + " doesn't parse")
)

// WalkMetadata reads the metadata of the objects after a sequence.
func (o Objects) WalkMetadata(
	ctx context.Context, after uint64, page func([]content.Metadata),
) error {
	var cfg jetstream.ConsumerConfig

	cfg.FilterSubject = metaSubjects + ">"

	return o.walk(ctx, cfg, after, func(messages []delivered) error {
		found := make([]content.Metadata, 0, len(messages))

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

			found = append(found, content.Metadata{
				Message: message.Message, Name: meta.Name, NUID: meta.NUID, Deleted: meta.Deleted,
			})
		}

		page(found)

		return nil
	})
}

// WalkChunks reads where every chunk is, without its bytes.
func (o Objects) WalkChunks(ctx context.Context, page func([]content.Chunk)) error {
	var cfg jetstream.ConsumerConfig

	cfg.FilterSubject, cfg.HeadersOnly = chunkSubjects+">", true

	return o.walk(ctx, cfg, 0, func(messages []delivered) error {
		found := make([]content.Chunk, 0, len(messages))

		for _, message := range messages {
			nuid := strings.TrimPrefix(message.subject, chunkSubjects)
			found = append(found, content.Chunk{Message: message.Message, NUID: nuid})
		}

		page(found)

		return nil
	})
}

// delivered is one message of a walk.
type delivered struct {
	content.Message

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

		messages = append(messages, delivered{
			Sequence: meta.Sequence.Stream, At: meta.Timestamp,
			subject: message.Subject(), data: message.Data(),
		})
	}

	return messages, errors.Join(batch.Error(), ctx.Err())
}

// NewestChunk returns the newest chunk of a NUID.
func (o Objects) NewestChunk(ctx context.Context, nuid string) (content.Message, bool, error) {
	return o.newest(ctx, chunkSubjects+nuid)
}

// NewestMetadata returns the newest metadata message of a name.
func (o Objects) NewestMetadata(
	ctx context.Context, name string,
) (content.Message, bool, error) {
	return o.newest(ctx, metaSubject(name))
}

func (o Objects) newest(ctx context.Context, subject string) (content.Message, bool, error) {
	var none content.Message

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

	return content.Message{Sequence: message.Sequence, At: message.Time}, true, nil
}

// PurgeChunks removes the chunks of one NUID up to a sequence.
func (o Objects) PurgeChunks(ctx context.Context, nuid string, through uint64) error {
	return o.purge(ctx, chunkSubjects+nuid, through)
}

// PurgeMetadata removes the metadata of one name up to a sequence.
func (o Objects) PurgeMetadata(ctx context.Context, name string, through uint64) error {
	return o.purge(ctx, metaSubject(name), through)
}

// oneSubject refuses a subject that would take more than one object with it: a
// NUID and an encoded name have no wildcard.
func oneSubject(subject string) error {
	if strings.ContainsAny(subject, "*> ") || strings.HasSuffix(subject, ".") {
		return contentError("remove from "+contentStream, errStreamRequest)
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
