// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"

	"go.tbhb.dev/afakt/internal/app/workload/content"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// The steps of an object store at which a test can make it fail.
const (
	putBefore = "put before"
	putAfter  = "put after"
	getFails  = "get"
	removes   = "remove"
)

var errObjects = errors.New("the object store failed")

// objects is an object store in memory, which fails where a test says.
type objects struct {
	mu     sync.Mutex
	stored map[string]object
	fail   map[string]bool
	number int
	held   func() // What the next Put waits in, once.
}

type object struct {
	nuid string
	data []byte
}

func newObjects() *objects {
	return &objects{
		mu:     sync.Mutex{},
		stored: map[string]object{},
		fail:   map[string]bool{},
		number: 0,
		held:   nil,
	}
}

// This store has no message below its objects. The leftovers have their tests
// with a real one.
func (*objects) WalkMetadata(context.Context, uint64, func([]content.Metadata)) error { return nil }

func (*objects) WalkChunks(context.Context, func([]content.Chunk)) error { return nil }

func (*objects) NewestChunk(context.Context, string) (content.Message, bool, error) {
	var none content.Message

	return none, false, nil
}

func (*objects) NewestMetadata(context.Context, string) (content.Message, bool, error) {
	var none content.Message

	return none, false, nil
}

func (*objects) PurgeChunks(context.Context, string, uint64) error { return nil }

func (*objects) PurgeMetadata(context.Context, string, uint64) error { return nil }

func (o *objects) Put(_ context.Context, name string, data []byte) (string, error) {
	o.mu.Lock()
	held := o.held
	o.held = nil
	o.mu.Unlock()

	if held != nil {
		held()
	}

	o.mu.Lock()
	defer o.mu.Unlock()

	if o.fail[putBefore] {
		return "", errObjects
	}

	o.number++
	nuid := strconv.Itoa(o.number)
	o.stored[name] = object{nuid: nuid, data: slices.Clone(data)}

	if o.fail[putAfter] {
		return "", errObjects
	}

	return nuid, nil
}

func (o *objects) Get(_ context.Context, name, nuid string, _ int64) ([]byte, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	found, known := o.stored[name]

	switch {
	case o.fail[getFails]:
		return nil, errObjects
	case !known || found.nuid != nuid:
		return nil, workload.ErrContentDamaged
	default:
		return slices.Clone(found.data), nil
	}
}

func (o *objects) Remove(_ context.Context, name, _ string) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.fail[removes] {
		return errObjects
	}

	delete(o.stored, name)

	return nil
}

// peek looks at an object, whatever the store is set to fail at.
func (o *objects) peek(name string) (object, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()

	found, known := o.stored[name]

	return found, known
}

// failing makes each of these steps fail, and every other one work.
func (o *objects) failing(steps ...string) {
	o.mu.Lock()
	defer o.mu.Unlock()

	clear(o.fail)

	for _, step := range steps {
		o.fail[step] = true
	}
}

// hold makes the next Put wait in wait.
func (o *objects) hold(wait func()) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.held = wait
}

func (o *objects) count() int {
	o.mu.Lock()
	defer o.mu.Unlock()

	return len(o.stored)
}

// damage changes the bytes of every object, or removes each one.
func (o *objects) damage(remove bool) {
	o.mu.Lock()
	defer o.mu.Unlock()

	for name, found := range o.stored {
		if remove {
			delete(o.stored, name)

			continue
		}

		found.data = slices.Clone(found.data)
		found.data[0]++
		o.stored[name] = found
	}
}
